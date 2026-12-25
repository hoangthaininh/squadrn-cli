package state

import (
	"bytes"
	"slices"
	"strings"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
)

// Notice is something Reconcile leaves to the user, or replaces with a backup.
type Notice struct {
	Path string
	Key  string // empty for a whole file
	// Replaced is set when the plan replaces a file changed outside squadrn, keeping a
	// backup of it; otherwise the path or key is kept as it is.
	Replaced bool
}

// Reconcile turns the desired state, every change a create as the adapters return them,
// into the plan that brings the disk there, judged against the manifest and the files:
//
//   - a file is created when missing and replaced when it differs; one changed outside
//     squadrn is replaced with a backup and a notice;
//   - a link is created or pointed at its target;
//   - the keys of one JSON or TOML file become a single change of that file: a key is written when
//     missing, or when it still holds the value squadrn wrote; a key the user set or changed
//     is kept with a notice;
//   - a manifest entry inside scope that nothing desires any more is removed when it still
//     holds what squadrn wrote: a created file is deleted, a modified one restored from its
//     backup, a key taken out. Anything changed since is kept with a notice. An entry for a
//     file or key already gone is dropped from m, which the caller saves.
//
// Changes with Do pass through. The order of the result is not meaningful; the caller sorts.
func Reconcile(desired Plan, m *Manifest, scope func(path string) bool) (Plan, []Notice, error) {
	r := reconciler{m: m, wanted: map[string]bool{}, keyed: map[string][]Change{}}
	for _, c := range desired {
		var err error
		switch {
		case c.Do != nil:
			r.plan = append(r.plan, c)
		case c.JSONKey != "":
			if _, ok := r.keyed[c.Path]; !ok {
				r.keyedOrder = append(r.keyedOrder, c.Path)
			}
			r.keyed[c.Path] = append(r.keyed[c.Path], c)
		case c.Symlink != "":
			r.wanted[c.Path] = true
			err = r.link(c)
		default:
			r.wanted[c.Path] = true
			err = r.file(c)
		}
		if err != nil {
			return nil, nil, err
		}
	}
	for _, e := range m.Entries {
		if e.JSONKey != "" && scope(e.Path) {
			if _, ok := r.keyed[e.Path]; !ok {
				r.keyed[e.Path] = nil
				r.keyedOrder = append(r.keyedOrder, e.Path)
			}
		}
	}
	for _, path := range r.keyedOrder {
		if err := r.keys(path, r.keyed[path]); err != nil {
			return nil, nil, err
		}
	}
	for _, e := range m.Entries {
		if e.JSONKey == "" && scope(e.Path) && !r.wanted[e.Path] {
			if err := r.cleanup(e); err != nil {
				return nil, nil, err
			}
		}
	}
	m.Entries = slices.DeleteFunc(m.Entries, func(e Entry) bool { return slices.Contains(r.stale, e) })
	return r.plan, r.notices, nil
}

type reconciler struct {
	m          *Manifest
	plan       Plan
	notices    []Notice
	wanted     map[string]bool
	keyed      map[string][]Change
	keyedOrder []string
	stale      []Entry // entries for what is already gone, nothing desiring it
}

// add plans c from cur, what its file held when c was worked out: Apply stops when the file
// has changed since. A hash read any later would hide a save made in between.
func (r *reconciler) add(c Change, cur current) {
	c.Planned, c.Before = true, cur.hash()
	r.plan = append(r.plan, c)
}

func (r *reconciler) keep(path, key string) {
	r.notices = append(r.notices, Notice{Path: path, Key: key})
}

func (r *reconciler) file(c Change) error {
	cur, err := readCurrent(c.Path)
	if err != nil {
		return err
	}
	if c.Mode == 0 {
		c.Mode = privateMode
	}
	switch {
	case !cur.exists:
		c.Action = ActionCreate
		r.add(c, cur)
		return nil
	case cur.link:
		return msg.New("state.symlink", map[string]string{"path": c.Path})
	case cur.dir:
		r.keep(c.Path, "")
		return nil
	case bytes.Equal(cur.data, c.Content) && cur.mode == c.Mode.Perm():
		return nil
	}
	edited := cur.hash() != r.m.entry(c.Path).After
	if edited {
		r.notices = append(r.notices, Notice{Path: c.Path, Replaced: true})
	}
	c.Action = ActionModify
	r.add(c, cur)
	return nil
}

func (r *reconciler) link(c Change) error {
	cur, err := readCurrent(c.Path)
	if err != nil {
		return err
	}
	switch {
	case !cur.exists:
		c.Action = ActionCreate
	case cur.dir:
		r.keep(c.Path, "") // a folder the agent made there; not squadrn's to remove
		return nil
	case cur.link && cur.target == c.Symlink:
		return nil
	case c.Yield && cur.hash() != r.m.entry(c.Path).After:
		r.keep(c.Path, "")
		return nil
	default:
		if cur.hash() != r.m.entry(c.Path).After {
			r.notices = append(r.notices, Notice{Path: c.Path, Replaced: true})
		}
		c.Action = ActionModify
	}
	r.add(c, cur)
	return nil
}

// keys merges the desired keys of the file at path, and removes the keys the manifest
// holds there that nothing desires any more. A file that only loses keys, as at uninstall,
// and that squadrn cannot edit (a link, or not JSON) is kept with a notice rather than
// stopping the whole plan; a file left as an empty object is deleted.
func (r *reconciler) keys(path string, desired []Change) error {
	cur, err := readCurrent(path)
	if err != nil {
		return err
	}
	cleanupOnly := len(desired) == 0
	if cur.link {
		if cleanupOnly {
			r.keep(path, "")
			return nil
		}
		return msg.New("state.symlink", map[string]string{"path": path})
	}
	if cur.dir {
		r.keep(path, "")
		return nil
	}
	doc, err := openDoc(path, cur.data)
	if err != nil {
		if cleanupOnly || isTOML(path) { // Codex refuses to start on it, and doctor says so
			r.keep(path, "")
			return nil
		}
		return msg.New("config.invalid", map[string]string{"path": path, "reason": err.Error()})
	}
	if !cleanupOnly && desired[0].Seed != nil && (!cur.exists || cur.hash() == r.m.entry(path).After) {
		return r.seed(cur, desired)
	}
	r.adopt(path, cur.data, doc, desired)
	var keys []Key
	names := map[string]bool{}
	for _, c := range desired {
		name := c.JSONKey
		if p, ok := strings.CutSuffix(name, "[]"); ok {
			name = ElementKey(p, c.Content)
		}
		if names[name] {
			continue
		}
		names[name] = true
		value := canonical(c.Content)
		after := hashOf(value)
		st := doc.state(name)
		e, managed := r.m.keyEntry(path, name)
		managed = managed && cur.exists // a file that is gone is written anew (ADR 0077)
		switch {
		case c.Preserve && !offered(managed, st, e):
			// a key squadrn only offers, which the user set, changed or removed: theirs, quietly
		case !managed && st.owned && !st.present:
			doc.put(name, value)
			keys = append(keys, Key{Name: name, After: after})
		case !managed && st.present && st.hash == after:
			// the user already has it: theirs, so squadrn never takes it out
		case !managed:
			r.keep(path, name)
		case st.present && st.hash == e.After:
			if after != e.After {
				doc.put(name, value)
				keys = append(keys, Key{Name: name, After: after})
			}
		default:
			r.keep(path, name) // changed or removed since squadrn wrote it
		}
	}
	for _, e := range r.m.Entries {
		if e.Path != path || e.JSONKey == "" || names[e.JSONKey] {
			continue
		}
		st := doc.state(e.JSONKey)
		switch {
		case st.present && st.hash == e.After:
			doc.drop(e.JSONKey)
			keys = append(keys, Key{Name: e.JSONKey})
		case st.present || !st.owned:
			r.keep(path, e.JSONKey)
		default:
			r.stale = append(r.stale, e) // already gone: forget it, or a later wish for it is "kept"
		}
	}
	if !doc.ok() {
		r.keep(path, "") // written in a form squadrn does not edit
		return nil
	}
	if len(keys) == 0 {
		return nil
	}
	if t, ok := doc.(*tomlDoc); ok && cleanupOnly {
		t.dropComments()
	}
	c := Change{Action: ActionModify, Path: path, Content: doc.encode(), Mode: cur.mode, Keys: keys}
	switch {
	case !cur.exists:
		c.Action, c.Mode = ActionCreate, privateMode
	case cleanupOnly && doc.blank():
		// Nothing but squadrn's keys was there: no "{}" is left behind.
		c.Action, c.Content, c.Mode = ActionDelete, nil, 0
	}
	if len(desired) > 0 {
		c.Account = desired[0].Account
	}
	r.add(c, cur)
	return nil
}

// seed writes the whole file of desired from its Seed: a file that is not there, or that still
// is as an older squadrn wrote it whole.
func (r *reconciler) seed(cur current, desired []Change) error {
	c := Change{Action: ActionCreate, Path: desired[0].Path, Content: desired[0].Seed, Mode: privateMode, Account: desired[0].Account}
	if cur.exists {
		c.Action, c.Mode = ActionModify, cur.mode
	}
	doc, err := openDoc(c.Path, c.Content)
	if err != nil {
		return err
	}
	names := map[string]bool{}
	for _, d := range desired {
		after := hashOf(canonical(d.Content))
		if st := doc.state(d.JSONKey); st.hash != after {
			return msg.New("internal.unexpected", map[string]string{"summary": d.JSONKey + " is not in the seed of " + c.Path})
		}
		names[d.JSONKey] = true
		c.Keys = append(c.Keys, Key{Name: d.JSONKey, After: after})
	}
	for _, e := range r.m.Entries {
		if e.Path == c.Path && e.JSONKey != "" && !names[e.JSONKey] {
			c.Keys = append(c.Keys, Key{Name: e.JSONKey})
		}
	}
	r.forgetFile(c.Path)
	if bytes.Equal(cur.data, c.Content) && cur.exists {
		for _, k := range c.Keys {
			r.m.recordKey(c.Path, k) // the file is right; only the manifest changes
		}
		return nil
	}
	r.add(c, cur)
	return nil
}

// adopt turns the manifest's entry for a whole file into entries for its keys, once squadrn
// merges into a file it used to write whole (ADR 0071). The file has been edited since. When
// that only added to its end, as Codex does, what squadrn wrote is still its beginning, known
// by its hash, and every key there is squadrn's; otherwise only a key holding what squadrn
// would write now is.
func (r *reconciler) adopt(path string, data []byte, doc keyDoc, desired []Change) {
	if len(desired) == 0 || r.m.index(path) < 0 {
		return
	}
	var wrote keyDoc
	after := r.m.entry(path).After
	for i := range data {
		if data[i] == '\n' && hashOf(data[:i+1]) == after {
			wrote, _ = openDoc(path, data[:i+1])
			break
		}
	}
	r.forgetFile(path)
	for _, c := range desired {
		st := doc.state(c.JSONKey)
		if st.present && (st.hash == hashOf(canonical(c.Content)) || wrote != nil && wrote.state(c.JSONKey) == st) {
			r.m.recordKey(path, Key{Name: c.JSONKey, After: st.hash})
		}
	}
}

// forgetFile drops the whole-file entry of path, which its keys replace.
func (r *reconciler) forgetFile(path string) {
	if i := r.m.index(path); i >= 0 {
		r.m.Entries = slices.Delete(r.m.Entries, i, i+1)
	}
}

// offered reports whether squadrn may write a key it only offers (Change.Preserve): one
// the file lacks and squadrn never wrote, or one still holding what squadrn wrote.
func offered(managed bool, st keyState, e Entry) bool {
	if managed {
		return st.present && st.hash == e.After
	}
	return !st.present && st.owned
}

// cleanup undoes a file or link entry nothing desires any more, if it still holds what
// squadrn wrote.
func (r *reconciler) cleanup(e Entry) error {
	cur, err := readCurrent(e.Path)
	if err != nil {
		return err
	}
	switch {
	case !cur.exists:
		r.stale = append(r.stale, e)
		return nil
	case cur.dir || cur.hash() != e.After:
		r.keep(e.Path, "")
		return nil
	case e.Action == EntryCreated:
		r.add(Change{Action: ActionDelete, Path: e.Path}, cur)
		return nil
	}
	orig, err := readCurrent(e.Backup)
	if err != nil {
		return err
	}
	switch {
	case orig.link:
		r.add(Change{Action: ActionModify, Path: e.Path, Symlink: orig.target}, cur)
	case orig.exists && !orig.dir:
		r.add(Change{Action: ActionModify, Path: e.Path, Content: orig.data, Mode: orig.mode}, cur)
	default:
		r.keep(e.Path, "") // the backup is gone: leave the file rather than lose it
	}
	return nil
}

// SortBy orders a plan by rank, then by path, so equal inputs give equal plans (INV-4).
func (pl Plan) SortBy(rank func(Change) int) {
	slices.SortStableFunc(pl, func(a, b Change) int {
		if d := rank(a) - rank(b); d != 0 {
			return d
		}
		return strings.Compare(a.Path, b.Path)
	})
}
