package hook

import (
	"context"
	"errors"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"mvdan.cc/sh/v3/syntax"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
)

// GuardBash blocks destructive shell commands before Claude Code runs them (spec "Quy tắc
// của guard-bash"). It is a safety net against mistakes, not a security boundary;
// neither is the sandbox (Claude Code docs, Sandboxing).
const GuardBash = "guard-bash"

const (
	maxCommand    = 64 << 10 // longer commands are blocked: checking them would cost too much
	maxDepth      = 8        // levels of sh -c, eval and here-documents fed to a shell
	maxUnwrap     = 16       // wrappers peeled off one command, as in sudo env timeout rm
	maxResync     = 64       // parse errors one script may recover from before it is blocked
	maxCuts       = 8        // places tried to cut a script before an error
	maxMissing    = 64       // closing tokens a script cut before an error may lack
	guardDeadline = 3 * time.Second
)

// guardBash checks tool_input.command whatever the tool: on PreToolUse the Bash matcher also
// matches Monitor commands (Claude Code docs, Hooks, "Matcher patterns").
func guardBash(ctx context.Context, in Input) Result {
	return checkBashCommand(ctx, in, &checker{})
}

func checkBashCommand(ctx context.Context, in Input, c *checker) Result {
	command, _ := in.ToolInput["command"].(string)
	if command == "" {
		return Result{Exit: ExitAllow}
	}
	if len(command) > maxCommand {
		return blockBash(msg.Text("hook.bash.too_long", nil))
	}
	switch {
	case !runChecker(ctx, c, command):
		return blockBash(msg.Text("hook.bash.too_slow", nil))
	case c.reason != "":
		return blockBash(c.reason)
	case c.unparsed:
		return Result{Exit: ExitAllow, event: msg.Text("hook.log.unparsed", nil)}
	}
	return Result{Exit: ExitAllow}
}

// runChecker runs c on command and reports whether it ended before ctx did; c is not to be read
// when it did not.
func runChecker(ctx context.Context, c *checker, command string) bool {
	if ctx.Err() != nil {
		return false
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer func() {
			if recover() != nil {
				*c = checker{} // a safety net that breaks lets the command through
			}
		}()
		checkCommand(c, command)
	}()
	select {
	case <-done:
		return true
	case <-ctx.Done():
		return false
	}
}

func blockBash(reason string) Result {
	return Result{Exit: ExitBlock, Stderr: msg.Text("hook.bash.blocked", map[string]string{"reason": reason}) +
		"\n" + msg.Text("hook.bash.intended", nil) + "\n"}
}

// checkCommand runs the check; tests replace it to make it panic.
var checkCommand = (*checker).run

// checker walks one command and keeps the first reason to block it.
type checker struct {
	reason   string // the first rule broken, as text; empty while nothing matched
	unparsed bool   // part of the command was not valid shell and went unchecked
	// secretsOnly leaves only the rule that keeps squadrn's own secrets out of a transcript.
	secretsOnly bool
	// allowed are commands to look for, each as its words, and found the first one the script runs
	// itself, not through another shell, where no allow rule reaches it (ADR 0088).
	allowed [][]string
	found   string
	// visit sees every command, through any shell, and sets approval, the question for one that
	// approves a change of the profile (ADR 0089).
	visit    func(argv []arg)
	approval string
}

func (c *checker) run(command string) { c.script(command, 0) }

func (c *checker) block(reason string) {
	if !c.secretsOnly {
		c.stop(reason)
	}
}

// stop blocks at every safety level: a secret of squadrn's, or a command that cannot be checked
// for one.
func (c *checker) stop(reason string) {
	if c.reason == "" {
		c.reason = reason
	}
}

// script checks shell source at a nesting depth. A syntax error does not end the check: a
// shell runs what comes before and, for a mistake found only when a part is expanded, what
// comes after, and zsh syntax that bash rejects runs in zsh, the shell Claude Code often
// uses. So the source is parsed as bash, then as zsh; with an error in both, everything
// before the error is checked, the start of the statement that holds it included (ADR 0056),
// and the check resumes at the next ;, &, | or newline past it (ADR 0036).
func (c *checker) script(src string, depth int) {
	if depth > maxDepth {
		c.stop(msg.Text("hook.bash.too_deep", nil))
		return
	}
	for resyncs := 0; ; resyncs++ {
		stmts, at := parse(src)
		for _, stmt := range stmts {
			c.walk(stmt, depth)
			if c.reason != "" {
				return
			}
		}
		if at < 0 {
			return
		}
		c.unparsed = true
		next := resync(src, at)
		if next < 0 {
			return
		}
		if resyncs == maxResync {
			c.stop(msg.Text("hook.bash.too_broken", nil))
			return
		}
		src = src[next:]
	}
}

// dialects are tried in order; the first that parses the whole source wins.
var dialects = []syntax.LangVariant{syntax.LangBash, syntax.LangZsh}

// parse returns the statements of src and -1, or, when no dialect parses all of it, what the
// dialect that got furthest read before the error and the error's offset.
func parse(src string) ([]*syntax.Stmt, int) {
	var best []*syntax.Stmt
	var bestLang syntax.LangVariant
	bestAt := -1
	for _, lang := range dialects {
		stmts, at := parseAs(src, lang)
		if at < 0 {
			return stmts, -1
		}
		if at > bestAt {
			best, bestAt, bestLang = stmts, at, lang
		}
	}
	return beforeError(src, bestAt, bestLang, best), bestAt
}

// beforeError returns the statements of src up to the error at offset at. The parser drops
// the whole statement that holds the error, such as rm -rf ~ && echo $(( 1 + )), yet a shell
// runs the commands in front of a part it cannot expand. So the source is cut at the error,
// or at a separator before it, and parsed again with the missing closing tokens filled in.
// stmts, the complete statements before the error, are returned when no cut parses.
func beforeError(src string, at int, lang syntax.LangVariant, stmts []*syntax.Stmt) []*syntax.Stmt {
	at = min(at, len(src))
	for range maxCuts {
		cut, bad := parseAs(src[:at], lang, syntax.RecoverErrors(maxMissing))
		if bad < 0 {
			if len(cut) < len(stmts) {
				return stmts // cut into the statements already read
			}
			return cut
		}
		if at = strings.LastIndexAny(src[:at], separators); at < 0 {
			break
		}
	}
	return stmts
}

// parseAs parses src in one dialect. A parser that panics, as the experimental zsh support
// might, counts as an error after the statements it returned.
func parseAs(src string, lang syntax.LangVariant, options ...syntax.ParserOption) (stmts []*syntax.Stmt, at int) {
	end := func() int {
		if len(stmts) == 0 {
			return 0
		}
		return int(stmts[len(stmts)-1].End().Offset())
	}
	defer func() {
		if recover() != nil {
			at = end()
		}
	}()
	p := syntax.NewParser(append(options, syntax.Variant(lang))...)
	for stmt, err := range p.StmtsSeq(strings.NewReader(src)) {
		if err != nil {
			return stmts, max(errorOffset(err), end())
		}
		stmts = append(stmts, stmt)
	}
	return stmts, -1
}

func errorOffset(err error) int {
	var pos syntax.Pos
	var pe syntax.ParseError
	var le syntax.LangError
	switch {
	case errors.As(err, &pe):
		pos = pe.Pos
	case errors.As(err, &le):
		pos = le.Pos
	}
	if !pos.IsValid() {
		return 0
	}
	return int(pos.Offset())
}

// separators are where a script is cut before a syntax error and checked again after it.
const separators = ";&|\n"

// resync returns where checking resumes after an error at offset at: past the first run of
// separators at or after it, or -1 when none follows.
func resync(src string, at int) int {
	at = min(at, len(src))
	i := strings.IndexAny(src[at:], separators)
	if i < 0 {
		return -1
	}
	i += at
	for i < len(src) && strings.IndexByte(separators, src[i]) >= 0 {
		i++
	}
	return i
}

func (c *checker) walk(node syntax.Node, depth int) {
	syntax.Walk(node, func(n syntax.Node) bool {
		if c.reason != "" {
			return false
		}
		switch x := n.(type) {
		case *syntax.Stmt:
			c.stmt(x, depth)
		case *syntax.CallExpr:
			c.call(x.Args, depth)
		case *syntax.DeclClause:
			c.decl(x)
		case *syntax.BinaryCmd:
			if (x.Op == syntax.Pipe || x.Op == syntax.PipeAll) && readsScript(x.Y) && downloads(x.X) {
				c.block(msg.Text("hook.bash.pipe_shell", nil))
			}
		}
		return c.reason == ""
	})
}

// stmt checks what a statement's redirections feed it: a secret file read with <, or a
// here-document given to a shell as its script.
func (c *checker) stmt(s *syntax.Stmt, depth int) {
	shell := readsScript(s)
	for _, r := range s.Redirs {
		switch r.Op {
		case syntax.RdrIn, syntax.RdrInOut:
			if r.Word == nil {
				continue
			}
			a := wordArg(r.Word)
			if secretFile(a) {
				c.block(msg.Text("hook.bash.secret_file", nil))
			} else if shell && fedDownload(a) {
				c.block(msg.Text("hook.bash.pipe_shell", nil))
			}
		case syntax.Hdoc, syntax.DashHdoc:
			if shell && r.Hdoc != nil {
				if downloads(r.Hdoc) {
					c.block(msg.Text("hook.bash.pipe_shell", nil))
				}
				c.script(rawText(r.Hdoc), depth+1)
			}
		case syntax.WordHdoc:
			if shell && r.Word != nil {
				if a := wordArg(r.Word); a.known {
					c.script(a.text(), depth+1)
				} else if downloads(r.Word) {
					c.block(msg.Text("hook.bash.pipe_shell", nil))
				}
			}
		}
	}
}

// rawText is a here-document body with expansions left out; the walk checks those itself.
func rawText(w *syntax.Word) string {
	var b strings.Builder
	for _, part := range w.Parts {
		if lit, ok := part.(*syntax.Lit); ok {
			b.WriteString(lit.Value)
		} else {
			b.WriteString(" x ")
		}
	}
	return b.String()
}

func (c *checker) decl(d *syntax.DeclClause) {
	if d.Variant == nil {
		return
	}
	variant := d.Variant.Value
	if variant != "export" && variant != "declare" && variant != "typeset" {
		return
	}
	var options string
	for _, a := range d.Args {
		if !a.Naked || a.Name != nil || a.Value == nil {
			return // a name: prints or sets that variable only
		}
		v := wordArg(a.Value)
		if !v.known || !strings.HasPrefix(v.value, "-") {
			return
		}
		options += v.value[1:]
	}
	// export prints the exported variables with no argument or -p only; declare and typeset
	// print every variable bare, with -p, or the exported ones with -x.
	dumps := strings.Trim(options, "p") == ""
	if variant != "export" {
		dumps = options == "" || strings.ContainsAny(options, "px")
	}
	if dumps {
		c.block(msg.Text("hook.bash.print_env", nil))
	}
}

// call checks one simple command, after peeling off the wrappers that run another command.
func (c *checker) call(words []*syntax.Word, depth int) {
	cmd := resolve(args(words))
	if depth == 0 && c.found == "" {
		c.found = preset(c.allowed, cmd.argv)
	}
	if c.visit != nil {
		c.visit(cmd.argv)
	}
	if cmd.printsEnv {
		c.block(msg.Text("hook.bash.print_env", nil))
		return
	}
	if cmd.fetches {
		c.block(msg.Text("hook.bash.pipe_shell", nil))
		return
	}
	if isShell(cmd.name) {
		if sh := shellScript(cmd.argv[1:]); sh.inline != nil && sh.inline.known {
			cmd.scripts = append(cmd.scripts, sh.inline.text())
		}
	}
	for _, s := range cmd.scripts {
		c.script(s, depth+1)
		if c.reason != "" {
			return
		}
	}
	if len(cmd.argv) > 0 {
		if resolvesSecret(cmd) {
			c.stop(msg.Text("hook.bash.api_key", nil))
		} else if reason := rule(cmd.name, cmd.argv[1:]); reason != "" {
			c.block(reason)
		}
	}
}

// resolvesSecret reports a run of squadrn internal secret-resolve, which prints an API key
// whenever stdout is a pipe: squadrn or sqd by any path with secret-resolve among its
// arguments, or any program, such as one named by a variable, given both internal and
// secret-resolve (ADR 0029). A word that cannot be known after internal may be
// secret-resolve, and so may the words xargs appends, so those block too (ADR 0036).
func resolvesSecret(cmd command) bool {
	ours := cmd.name == "squadrn" || cmd.name == "sqd"
	words := map[string]bool{}
	internal, unknownFirst, unknownAfter, knownSub, first := false, false, false, false, true
	for _, a := range cmd.argv[1:] {
		option := a.known && strings.HasPrefix(a.value, "-")
		if !a.known {
			unknownAfter = unknownAfter || internal || unknownFirst
			unknownFirst = unknownFirst || first
		} else {
			words[a.value] = true
			internal = internal || a.value == "internal"
			knownSub = knownSub || !option && a.value != "internal"
		}
		first = first && option
	}
	switch {
	case words["secret-resolve"]:
		return ours || internal
	case unknownAfter && (internal || unknownFirst):
		return ours || cmd.name == "" && internal
	case cmd.viaXargs && ours:
		return !knownSub
	}
	return false
}

// command is a simple command with its wrappers peeled off.
type command struct {
	name      string // base name of the program, "" when not known
	argv      []arg
	scripts   []string // shell source the wrappers run: env -S, eval
	printsEnv bool
	fetches   bool // eval runs what a download prints, as in eval "$(curl ...)"
	viaXargs  bool // xargs appends words read from stdin
}

func resolve(argv []arg) command {
	var cmd command
	for range maxUnwrap {
		if len(argv) == 0 || !argv[0].known {
			cmd.argv = argv
			return cmd
		}
		name := argv[0].text()
		if name != "" {
			name = path.Base(name)
		}
		rest := argv[1:]
		switch name {
		case "sudo":
			rest = skipOptions(rest, "ughpCDrtUT", []string{"--user", "--group", "--host", "--prompt", "--chdir",
				"--close-from", "--role", "--type", "--other-user", "--command-timeout"})
		case "doas":
			rest = skipOptions(rest, "uC", nil)
		case "command":
			if hasFlag(rest, 'v') || hasFlag(rest, 'V') {
				return cmd // only looks the name up
			}
			rest = skipOptions(rest, "", nil)
		case "nohup", "builtin":
		case "setsid":
			rest = skipOptions(rest, "", nil)
		case "stdbuf":
			rest = skipOptions(rest, "ioe", []string{"--input", "--output", "--error"})
		case "caffeinate":
			rest = skipOptions(rest, "tw", nil)
		case "busybox":
			// busybox runs the applet its first argument names, as in busybox sh -c.
		case "nice":
			rest = skipOptions(rest, "n", []string{"--adjustment"})
		case "exec":
			rest = skipOptions(rest, "a", nil)
		case "timeout":
			rest = skipOptions(rest, "sk", []string{"--signal", "--kill-after"})
			if len(rest) > 0 {
				rest = rest[1:] // the duration
			}
		case "xargs":
			rest = skipXargs(rest)
			cmd.viaXargs = true
		case "env":
			var ok bool
			if rest, ok = skipEnv(rest, &cmd); !ok {
				return cmd
			}
		case "eval":
			if src, ok := joined(rest); ok {
				cmd.scripts = append(cmd.scripts, src)
			} else {
				cmd.fetches = slices.ContainsFunc(rest, func(a arg) bool { return !a.known && downloads(a.word) })
			}
			return cmd
		default:
			cmd.name, cmd.argv = name, argv
			return cmd
		}
		argv = rest
	}
	cmd.argv = argv
	return cmd
}

// skipEnv peels env's options and assignments. It reports false when env runs nothing:
// then it prints the environment, unless -i emptied it.
func skipEnv(rest []arg, cmd *command) ([]arg, bool) {
	ignore := false
	for len(rest) > 0 {
		s := rest[0].text()
		switch {
		case s == "--":
			rest = rest[1:]
			goto done
		case s == "-i" || s == "-" || s == "--ignore-environment":
			ignore = true
		case s == "-u" || s == "-C" || s == "--unset" || s == "--chdir":
			if len(rest) > 1 {
				rest = rest[1:]
			}
		case s == "-S" || s == "--split-string":
			if len(rest) > 1 && rest[1].known {
				cmd.scripts = append(cmd.scripts, joinArgs(rest[1:]))
			}
			return nil, false
		case strings.HasPrefix(s, "-S"):
			cmd.scripts = append(cmd.scripts, strings.TrimPrefix(s, "-S")+" "+joinArgs(rest[1:]))
			return nil, false
		case strings.HasPrefix(s, "-") && len(s) > 1:
		case strings.Contains(s, "=") && !strings.HasPrefix(s, "="):
		default:
			goto done
		}
		rest = rest[1:]
	}
done:
	if len(rest) == 0 {
		cmd.printsEnv = !ignore && len(cmd.scripts) == 0
		return nil, false
	}
	return rest, true
}

func joinArgs(as []arg) string {
	parts := make([]string, len(as))
	for i, a := range as {
		parts[i] = a.text()
	}
	return strings.Join(parts, " ")
}

// joined is eval's script: its arguments joined by spaces, when all are known.
func joined(as []arg) (string, bool) {
	for _, a := range as {
		if !a.known {
			return "", false
		}
	}
	return joinArgs(as), len(as) > 0
}

// skipOptions drops leading options. withValue lists the short options that take a value,
// written separately or attached; long lists the long ones that do, unless written with =.
func skipOptions(rest []arg, withValue string, long []string) []arg {
	for len(rest) > 0 {
		s := rest[0].text()
		switch {
		case s == "--":
			return rest[1:]
		case strings.HasPrefix(s, "--"):
			if slices.Contains(long, s) && len(rest) > 1 {
				rest = rest[1:]
			}
		case strings.HasPrefix(s, "-") && len(s) > 1:
			if takesValue(s[1:], withValue) && len(rest) > 1 {
				rest = rest[1:]
			}
		default:
			return rest
		}
		rest = rest[1:]
	}
	return rest
}

// takesValue reports whether a cluster of short options ends with one that takes the next
// word as its value: an option with a value attached, as in -n10, takes none.
func takesValue(cluster, withValue string) bool {
	for i := 0; i < len(cluster); i++ {
		if strings.IndexByte(withValue, cluster[i]) >= 0 {
			return i == len(cluster)-1
		}
	}
	return false
}

func skipXargs(rest []arg) []arg {
	for len(rest) > 0 {
		s := rest[0].text()
		switch {
		case s == "--":
			return rest[1:]
		case s == "-I" || s == "-n" || s == "-P" || s == "-L" || s == "-d" || s == "-E" || s == "-s" || s == "-a" ||
			s == "--max-args" || s == "--max-procs" || s == "--delimiter" || s == "--arg-file" ||
			s == "--max-chars" || s == "--process-slot-var":
			if len(rest) > 1 {
				rest = rest[1:]
			}
		case strings.HasPrefix(s, "-") && len(s) > 1:
		default:
			return rest
		}
		rest = rest[1:]
	}
	return rest
}

func hasFlag(as []arg, flag byte) bool {
	for _, a := range as {
		s := a.text()
		if s == "--" || !strings.HasPrefix(s, "-") || strings.HasPrefix(s, "--") {
			return false
		}
		if strings.IndexByte(s[1:], flag) >= 0 {
			return true
		}
	}
	return false
}

// rule returns the reason a command breaks a rule, or "" when it breaks none.
func rule(name string, rest []arg) string {
	switch {
	case name == "rm":
		if recursive(rest, "rR", "--recursive", true) {
			switch {
			case anyTarget(rest, rootHomeOrStar):
				return msg.Text("hook.bash.rm_root", nil)
			case anyTarget(rest, gitOrParent):
				return msg.Text("hook.bash.rm_repo", nil)
			}
		}
	case infraTools[name] != nil:
		if destroys(name, rest) {
			return msg.Text("hook.bash.destroy", nil)
		}
	case slices.Contains(packageRunners, name):
		if runnerDestroys(rest) {
			return msg.Text("hook.bash.destroy", nil)
		}
	case name == "git":
		switch push(rest) {
		case pushForce:
			return msg.Text("hook.bash.force_push", nil)
		case pushDelete:
			return msg.Text("hook.bash.push_delete", nil)
		}
	case name == "mkfs" || strings.HasPrefix(name, "mkfs."):
		return msg.Text("hook.bash.mkfs", nil)
	case name == "dd":
		for _, a := range rest {
			if dev, ok := strings.CutPrefix(a.text(), "of=/dev/"); ok && a.known && !harmlessDevice(dev) {
				return msg.Text("hook.bash.dd_device", nil)
			}
		}
		for _, a := range rest {
			if in, ok := strings.CutPrefix(a.value, "if="); ok && secretFile(arg{value: in, known: a.known}) {
				return msg.Text("hook.bash.secret_file", nil)
			}
		}
	case name == "chmod" || name == "chown":
		if recursive(rest, "R", "--recursive", false) && anyTarget(rest, isRoot) {
			return msg.Text("hook.bash.chmod_root", nil)
		}
	case name == "printenv":
		if !slices.ContainsFunc(rest, func(a arg) bool { return !strings.HasPrefix(a.text(), "-") }) {
			return msg.Text("hook.bash.print_env", nil)
		}
	case name == "set":
		if len(rest) == 0 { // set alone prints every variable
			return msg.Text("hook.bash.print_env", nil)
		}
	case name == "ps":
		if psShowsEnv(rest) {
			return msg.Text("hook.bash.print_env", nil)
		}
	case name == "source" || name == ".":
		if len(rest) > 0 && fedDownload(rest[0]) {
			return msg.Text("hook.bash.pipe_shell", nil)
		}
		if anySecret(rest) {
			return msg.Text("hook.bash.secret_file", nil)
		}
	case name == "cp":
		if anySecret(copySources(rest)) {
			return msg.Text("hook.bash.secret_file", nil)
		}
	case slices.Contains(fileReaders, name):
		if anySecret(rest) {
			return msg.Text("hook.bash.secret_file", nil)
		}
	case filters[name] != nil:
		if anySecret(filterFiles(rest, filters[name])) {
			return msg.Text("hook.bash.secret_file", nil)
		}
	case isShell(name):
		sh := shellScript(rest)
		if sh.file != nil && fedDownload(*sh.file) || sh.inline != nil && !sh.inline.known && downloads(sh.inline.word) {
			return msg.Text("hook.bash.pipe_shell", nil)
		}
	}
	return ""
}

// fedDownload reports whether a is a process substitution that downloads, as in
// bash <(curl ...).
func fedDownload(a arg) bool {
	if a.known || a.word == nil {
		return false
	}
	for _, part := range a.word.Parts {
		if ps, ok := part.(*syntax.ProcSubst); ok && downloads(ps) {
			return true
		}
	}
	return false
}

func isShell(name string) bool {
	switch name {
	case "sh", "bash", "zsh", "dash", "ksh", "mksh", "ash":
		return true
	}
	return false
}

// stdinPaths name the standard input as a file, as in source /dev/stdin.
var stdinPaths = []string{"/dev/stdin", "/dev/fd/0", "/proc/self/fd/0"}

func isStdin(a *arg) bool { return a != nil && a.known && slices.Contains(stdinPaths, a.value) }

// psShowsEnv reports a ps that prints the environment of processes: the e of the BSD
// syntax, as in ps eww or ps auxe, or -E on macOS. A value such as -o user is skipped.
func psShowsEnv(rest []arg) bool {
	const dashValue, bsdValue = "CGgOopqstUukN", "oOptUk"
	for i := 0; i < len(rest); i++ {
		s := rest[i].text()
		dash := strings.HasPrefix(s, "-")
		switch {
		case strings.HasPrefix(s, "--"):
			if !strings.Contains(s, "=") && i+1 < len(rest) && !strings.HasPrefix(rest[i+1].text(), "-") {
				i++
			}
			continue
		case !letters(strings.TrimPrefix(s, "-")):
			continue // a pid, a list or a value
		}
		cluster, withValue := s, bsdValue
		if dash {
			cluster, withValue = s[1:], dashValue
		}
		if j := strings.IndexAny(cluster, withValue); j >= 0 {
			if j == len(cluster)-1 {
				i++ // the value is the next word
			}
			cluster = cluster[:j]
		}
		if dash && strings.ContainsRune(cluster, 'E') || !dash && strings.ContainsRune(cluster, 'e') {
			return true
		}
	}
	return false
}

// shellArgs is how a shell was asked to get its script.
type shellArgs struct {
	inline *arg // the -c string
	file   *arg // the script file
	stdin  bool // reads its script from stdin: no -c and no file, or -s
}

func shellScript(rest []arg) shellArgs {
	var s shellArgs
	wantC, short := false, false
	for i := 0; i < len(rest); i++ {
		t := rest[i].text()
		switch {
		case t == "--" || t == "-":
			if i+1 < len(rest) {
				s.pick(&rest[i+1], wantC)
			}
			s.stdin = s.stdin || !wantC && s.file == nil
			return s
		case t == "-o" || t == "+o" || t == "-O" || t == "+O" || t == "--rcfile" || t == "--init-file":
			i++
		case !short && strings.HasPrefix(t, "--") && longOption(t[2:]):
			// bash reads long options only before the short ones
		case t != "" && t[0] == '-' && letters(t[1:]):
			short = true
			wantC = wantC || strings.ContainsRune(t[1:], 'c')
			s.stdin = s.stdin || strings.ContainsRune(t[1:], 's')
		case t != "" && t[0] == '+' && letters(t[1:]):
		default:
			s.pick(&rest[i], wantC)
			return s
		}
	}
	s.stdin = s.stdin || !wantC
	return s
}

// longOption reports a name such as login or init-file: letters and inner dashes.
func longOption(name string) bool {
	return letters(strings.ReplaceAll(name, "-", "a")) && !strings.HasPrefix(name, "-")
}

// letters reports a cluster of short options: one or more ASCII letters.
func letters(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if c := s[i] | 0x20; c < 'a' || c > 'z' {
			return false
		}
	}
	return true
}

func (s *shellArgs) pick(a *arg, wantC bool) {
	if wantC {
		s.inline = a
		return
	}
	s.file = a
}

// readsScript reports whether a statement is a shell reading its script from stdin, alone
// or inside a subshell or a brace group.
func readsScript(s *syntax.Stmt) bool {
	if s == nil {
		return false
	}
	var stmts []*syntax.Stmt
	switch x := s.Cmd.(type) {
	case *syntax.Subshell:
		stmts = x.Stmts
	case *syntax.Block:
		stmts = x.Stmts
	}
	if stmts != nil {
		return slices.ContainsFunc(stmts, readsScript)
	}
	call, ok := s.Cmd.(*syntax.CallExpr)
	if !ok {
		return false
	}
	cmd := resolve(args(call.Args))
	if cmd.name == "source" || cmd.name == "." {
		return len(cmd.argv) > 1 && isStdin(&cmd.argv[1])
	}
	if !isShell(cmd.name) {
		return false
	}
	sh := shellScript(cmd.argv[1:])
	return sh.stdin && sh.inline == nil || isStdin(sh.file)
}

// downloads reports whether a node runs curl or wget anywhere inside it.
func downloads(node syntax.Node) bool {
	found := false
	syntax.Walk(node, func(n syntax.Node) bool {
		if call, ok := n.(*syntax.CallExpr); ok {
			if name := resolve(args(call.Args)).name; name == "curl" || name == "wget" {
				found = true
			}
		}
		return !found
	})
	return found
}

// recursive reports whether the options ask for recursion: a short option in letters, alone
// or in a cluster, or the long option or, when abbrev is set, a prefix of it, as GNU allows.
func recursive(rest []arg, letters, long string, abbrev bool) bool {
	for _, a := range rest {
		s := a.text()
		switch {
		case s == "--":
			return false
		case strings.HasPrefix(s, "--"):
			if s == long || abbrev && len(s) >= 3 && strings.HasPrefix(long, s) {
				return true
			}
		case strings.HasPrefix(s, "-") && len(s) > 1:
			if strings.ContainsAny(s[1:], letters) {
				return true
			}
		}
	}
	return false
}

// anyTarget reports whether an operand, an argument that is not an option or comes after
// --, matches.
func anyTarget(rest []arg, match func(arg) bool) bool {
	operands := false
	for _, a := range rest {
		s := a.text()
		if !operands && s == "--" {
			operands = true
			continue
		}
		if !operands && strings.HasPrefix(s, "-") && len(s) > 1 {
			continue
		}
		if match(a) {
			return true
		}
	}
	return false
}

// rootHomeOrStar matches /, ~, $HOME, and a bare *, and everything directly inside the first
// three: /*, the hidden files of /.* (ADR 0056), and the folders of either with a trailing /.
func rootHomeOrStar(a arg) bool {
	if !a.known {
		return false
	}
	if a.value == markStar {
		return true
	}
	target := strings.TrimRight(a.value, "/")
	if hidden, ok := strings.CutSuffix(target, "/."+markStar); ok {
		target = hidden
	} else {
		target = strings.TrimSuffix(target, "/"+markStar)
	}
	switch strings.TrimRight(target, "/") {
	case markTilde, markHome:
		return true
	case "":
		return strings.HasPrefix(a.value, "/")
	}
	return false
}

// gitOrParent matches a .git folder, whose history no remote may have yet, and a parent of the
// current folder, or everything in it (ADR 0075).
func gitOrParent(a arg) bool {
	if !a.known {
		return false
	}
	target := path.Clean(strings.TrimSuffix(strings.TrimRight(a.value, "/"), "/"+markStar))
	// .git itself or .git*, which holds it; .* is the hidden files of some folder. A quoted star
	// is a name, not a glob.
	if start, _, glob := strings.Cut(path.Base(target), markStar); start == ".git" || glob && (start == ".g" || start == ".gi") {
		return true
	}
	return target == ".." || strings.HasSuffix(target, "/..") && strings.HasPrefix(target, "../")
}

// infraTools take down what runs somewhere else; each has the words that do it.
var infraTools = map[string][]string{
	"terraform": {"destroy"}, "tofu": {"destroy"}, "cdk": {"destroy"}, "aws-cdk": {"destroy"},
	"terragrunt": {"destroy", "destroy-all"}, "pulumi": {"destroy", "down", "dn"},
}

// infraReads are first words that show or prepare something, whatever comes after them.
var infraReads = []string{
	"help", "plan", "show", "output", "workspace", "config", "state", "fmt", "validate", "logs", "preview", "import", "init", "new",
}

// destroys reports a command of the infrastructure tool name that takes everything down, or
// Terraform's apply -destroy. The word counts wherever it stands: it may follow the value of an
// option, as in pulumi --stack prod destroy, or another command, as in terragrunt run-all
// destroy. A plan or the help of it changes nothing.
func destroys(name string, rest []arg) bool {
	first, found := "", false
	for _, a := range rest {
		s := a.text()
		option, value, valued := strings.Cut(strings.TrimPrefix(s, "-"), "=")
		on, err := strconv.ParseBool(value)
		switch {
		case s == "-h" || s == "-help" || s == "--help" || s == "plan" && !found:
			return false
		case strings.HasPrefix(s, "-") && strings.TrimPrefix(option, "-") == "destroy" && (!valued || err == nil && on), slices.Contains(infraTools[name], s):
			found = true
		}
		if first == "" && !strings.HasPrefix(s, "-") {
			first = s
		}
	}
	// pulumi stack select shows; terragrunt stack run runs.
	reads := slices.Contains(infraReads, first) || first == "stack" && name == "pulumi"
	return found && !reads
}

// packageRunners run a tool of a Node package, as in npx cdk destroy; with one of packageOwn
// first they do something else.
var (
	packageRunners = []string{"npx", "bunx", "pnpx", "npm", "pnpm", "yarn", "bun"}
	packageOwn     = []string{"test", "t", "start", "add", "install", "i", "remove", "uninstall"}
)

// runnerDestroys is destroys for a tool started by a package runner.
func runnerDestroys(rest []arg) bool {
	for i, a := range rest {
		s := a.text()
		if i == 0 && slices.Contains(packageOwn, s) {
			return false
		}
		if i > 0 && (rest[i-1].text() == "-c" || rest[i-1].text() == "--call") { // a command line in one word
			var words []arg
			for _, w := range strings.Fields(s) {
				words = append(words, arg{value: w, known: true})
			}
			return runnerDestroys(words)
		}
		tool, _, _ := strings.Cut(path.Base(s), "@") // cdk@2, ./node_modules/.bin/cdk
		if infraTools[tool] != nil {
			return destroys(tool, rest[i+1:])
		}
	}
	return false
}

func isRoot(a arg) bool {
	return a.known && strings.HasPrefix(a.value, "/") && trimTail(a.value) == ""
}

func trimTail(s string) string {
	s = strings.TrimSuffix(s, "/"+markStar)
	return strings.TrimRight(s, "/")
}

func harmlessDevice(dev string) bool {
	switch dev {
	case "null", "stdout", "stderr", "tty":
		return true
	}
	n, ok := strings.CutPrefix(dev, "fd/")
	return ok && n != "" && strings.Trim(n, "0123456789") == "" // /dev/fd/N only, never a path
}

// copySources are the files cp reads: its operands but the last, which it writes, as in
// cp .env.example .env. With the target in an option, or one operand, it is all of them.
func copySources(rest []arg) []arg {
	var operands []arg
	for _, a := range rest {
		s := a.text()
		if strings.HasPrefix(s, "--t") {
			return rest
		}
		if cluster, _, _ := strings.Cut(s, "S"); strings.HasPrefix(s, "-") && !strings.HasPrefix(s, "--") && strings.Contains(cluster, "t") {
			return rest // -t, also among others as in -rt; what follows -S is its value
		}
		if !strings.HasPrefix(s, "-") {
			operands = append(operands, a)
		}
	}
	if len(operands) < 2 {
		return rest
	}
	return operands[:len(operands)-1]
}

func anySecret(rest []arg) bool { return slices.ContainsFunc(rest, secretFile) }

// envTemplates end the names of .env files made to be shared, such as .env.example.
var envTemplates = []string{".example", ".sample", ".template", ".dist"}

// sshKeys are the names ssh-keygen gives private keys, _sk aside. credentialNames are files that hold a sign-in wherever they are; credentialPaths are the
// ends of the paths of others, whose names alone say little.
var (
	sshKeys         = []string{"id_rsa", "id_dsa", "id_ecdsa", "id_ed25519"}
	credentialNames = []string{".netrc", ".pgpass", ".git-credentials", ".credentials.json"}
	credentialPaths = []string{
		"/.aws/credentials", "/.docker/config.json", "/.kube/config", "/gh/hosts.yml", "/.codex/auth.json",
		"/gcloud/application_default_credentials.json",
	}
)

// keepsCredentials reports a private SSH key or a file where a common tool keeps a sign-in
// (ADR 0075). Public keys, known_hosts and SSH's own config are not secret.
func keepsCredentials(full, base string) bool {
	if strings.HasPrefix(base, "id_") && !strings.HasSuffix(base, ".pub") {
		if slices.Contains(sshKeys, strings.TrimSuffix(base, "_sk")) {
			return true
		}
	}
	if slices.Contains(credentialNames, base) {
		return true
	}
	full = "/" + full // .aws/credentials, from the home folder
	if !strings.ContainsAny(base, "*?[") {
		return slices.ContainsFunc(credentialPaths, func(end string) bool { return strings.HasSuffix(full, end) })
	}
	// A glob in the folder of one, as ~/.ssh/* or ~/.aws/cred*.
	dir := path.Dir(full)
	hits := func(name string) bool {
		ok, err := path.Match(base, name)
		return err == nil && ok
	}
	if strings.HasSuffix(dir, "/.ssh") || strings.HasPrefix(base, "id_") {
		return slices.ContainsFunc(sshKeys, func(key string) bool { return hits(key) || hits(key+"_sk") })
	}
	return slices.ContainsFunc(credentialPaths, func(end string) bool {
		// gh alone may be any folder; in ~/.config it is the tool's.
		return (strings.HasPrefix(end, "/.") || strings.Contains(dir, "/.config/")) && strings.HasSuffix(dir, path.Dir(end)) && hits(path.Base(end))
	})
}

// secretFile matches the patterns of the Read deny rules: .env*, *.pem and *.key, apart from
// .env templates; a file with a sign-in; and a glob that would name such a file, as .en? or *.p?m, unless it names ordinary files too,
// as * does.
func secretFile(a arg) bool {
	if !a.known {
		return false
	}
	full := a.text()
	base := path.Base(full)
	if strings.HasPrefix(base, ".env") && slices.Contains(envTemplates, path.Ext(base)) {
		return false
	}
	if keepsCredentials(full, base) {
		return true
	}
	if strings.HasPrefix(base, ".env") || strings.HasSuffix(base, ".pem") || strings.HasSuffix(base, ".key") {
		return true
	}
	if !strings.ContainsAny(base, "*?[") {
		return false
	}
	matches := func(names ...string) bool {
		return slices.ContainsFunc(names, func(name string) bool {
			ok, err := path.Match(base, name)
			return err == nil && ok
		})
	}
	if matches("main.go", "README", "notes.txt", ".gitignore") {
		return false
	}
	// A glob matches a leading dot only when it spells one.
	return strings.HasPrefix(base, ".") && (matches(".env", ".env.local") || matches(credentialNames...)) || matches("server.pem", "server.key")
}

// What a git push does that guard-bash blocks.
const (
	pushPlain = iota
	pushForce
	pushDelete
)

// pushOptions are the long options of git push, which git accepts abbreviated to any
// unique prefix; valued take a value, in the next word unless written with =.
var pushOptions = []string{
	"all", "branches", "mirror", "tags", "follow-tags", "atomic", "dry-run", "porcelain", "delete",
	"prune", "verbose", "quiet", "progress", "force", "force-with-lease", "force-if-includes",
	"set-upstream", "thin", "receive-pack", "exec", "repo", "recurse-submodules", "verify", "signed",
	"push-option", "ipv4", "ipv6", "no-verify",
}

var pushValued = []string{"receive-pack", "exec", "repo", "recurse-submodules", "push-option"}

// gitLong returns the option of names that s, a word after --, spells in full or as a
// unique prefix, and whether it was negated with no-; "" when it spells none or several,
// which git refuses.
func gitLong(s string, names []string) (string, bool) {
	s, _, _ = strings.Cut(s, "=")
	if slices.Contains(names, s) {
		return s, false
	}
	match := func(s string) string {
		found := ""
		for _, n := range names {
			if strings.HasPrefix(n, s) {
				if found != "" {
					return ""
				}
				found = n
			}
		}
		return found
	}
	if name := match(s); name != "" {
		return name, false
	}
	if rest, ok := strings.CutPrefix(s, "no-"); ok && rest != "" {
		if slices.Contains(names, rest) {
			return rest, true
		}
		return match(rest), true
	}
	return "", false
}

// sharedBranches are names other people or a deployment build on; ownBranch takes the rest.
var sharedBranches = []string{
	"main", "master", "trunk", "develop", "development", "dev", "staging", "stage", "production", "prod",
	"release", "releases", "stable", "gh-pages", "HEAD",
}

// deployedBranches are the ones of them whose name with more after it, as release/1.2 or
// release-1.2, is shared too; dev/new-login and release-notes-page are somebody's own.
var deployedBranches = regexp.MustCompile(`^(releases?|stable|staging|stage|production|prod)(/|[-_]v?[0-9])`)

// tagName is a version; 123 alone is more likely an issue's number.
var tagName = regexp.MustCompile(`^(v?[0-9]+\.[0-9]|v[0-9]+($|-(rc|alpha|beta)))`)

// ownBranch reports a branch that may be deleted on the remote, as after its pull request is
// merged: a plain name that is not shared, a release's or a tag's (ADR 0075).
func ownBranch(ref string) bool {
	// git completes heads/main and tags/v1 as it does main and v1.
	name := strings.TrimPrefix(strings.TrimPrefix(ref, "refs/"), "heads/")
	if strings.HasPrefix(ref, "refs/") && !strings.HasPrefix(ref, "refs/heads/") || strings.HasPrefix(name, "tags/") {
		return false
	}
	return name != "" && !strings.ContainsAny(name, "*?[") && !slices.Contains(sharedBranches, name) &&
		!deployedBranches.MatchString(name) && !tagName.MatchString(name)
}

// push reports a git push that deletes remote refs (--mirror, --prune, or --delete, -d or a
// :branch refspec of anything but a branch of one's own), else one that forces (--force or -f, even with a
// lease, since --force applies to every ref the lease does not name, or a +refspec without
// a lease), else pushPlain. Long options count abbreviated as git reads them, and -c
// settings that make a push mirror or force count as the option would (ADR 0036).
func push(rest []arg) int {
	globals := gitConfig(rest)
	rest = skipOptions(rest, "Cc", []string{"--git-dir", "--work-tree", "--namespace", "--super-prefix", "--config-env", "--exec-path"})
	if len(rest) > 0 {
		if alias, ok := globals.aliases[rest[0].text()]; ok && rest[0].known {
			return push(append(alias, rest[1:]...))
		}
	}
	if len(rest) == 0 || rest[0].text() != "push" {
		return pushPlain
	}
	force, lease, del, plus := false, false, globals.deletes, globals.plus
	deletes := map[string]bool{}
	operands, dashes := 0, false
	var refs []arg // what is pushed, after the remote
	for i := 1; i < len(rest); i++ {
		s := rest[i].text()
		switch {
		case s == "--" && !dashes:
			dashes = true
		case strings.HasPrefix(s, "--") && !dashes:
			name, negated := gitLong(s[2:], pushOptions)
			switch name {
			case "force":
				force = !negated
			case "force-with-lease":
				lease = !negated
			case "delete", "mirror", "prune":
				deletes[name] = !negated
			}
			if slices.Contains(pushValued, name) && !negated && !strings.Contains(s, "=") {
				i++
			}
		case strings.HasPrefix(s, "-") && len(s) > 1 && !dashes:
			cluster, value, valued := strings.Cut(s[1:], "o") // -o takes the rest as its value
			force = force || strings.ContainsRune(cluster, 'f')
			deletes["delete"] = deletes["delete"] || strings.ContainsRune(cluster, 'd')
			if valued && value == "" {
				i++
			}
		case strings.HasPrefix(s, "+") && len(s) > 1:
			plus = true
			if operands++; operands > 1 { // +:main deletes too
				refs = append(refs, arg{value: s[1:], known: rest[i].known, word: rest[i].word})
			}
		default:
			operands++
			if operands > 1 {
				refs = append(refs, rest[i])
			}
		}
	}
	for _, ref := range refs {
		name, byColon := strings.CutPrefix(ref.text(), ":")
		if (byColon && name != "" || deletes["delete"]) && (!ref.known || name == "tag" || !ownBranch(name)) { // tag v1 names a tag
			del = true
		}
	}
	switch {
	case del || deletes["mirror"] || deletes["prune"] || deletes["delete"] && len(refs) == 0:
		return pushDelete
	case force || plus && !lease:
		return pushForce
	}
	return pushPlain
}

// gitSettings is what git -c settings change for a push.
type gitSettings struct {
	deletes bool             // remote.<name>.mirror is true, or a push refspec deletes
	plus    bool             // a remote.<name>.push refspec forces
	aliases map[string][]arg // alias.<name> that runs a git command
}

// gitConfig reads the -c settings before git's subcommand.
func gitConfig(rest []arg) gitSettings {
	g := gitSettings{aliases: map[string][]arg{}}
	for i := 0; i < len(rest); i++ {
		s := rest[i].text()
		var setting string
		switch {
		case s == "-c" && i+1 < len(rest):
			i++
			if !rest[i].known {
				continue
			}
			setting = rest[i].value
		case strings.HasPrefix(s, "-c") && rest[i].known:
			setting = s[2:]
		case s == "-C" || s == "--git-dir" || s == "--work-tree" || s == "--namespace" || s == "--config-env" || s == "--exec-path":
			i++
			continue
		case strings.HasPrefix(s, "-"):
			continue
		default:
			return g
		}
		key, value, _ := strings.Cut(setting, "=")
		parts := strings.Split(key, ".")
		section, last := strings.ToLower(parts[0]), strings.ToLower(parts[len(parts)-1])
		switch {
		case section == "remote" && len(parts) >= 3 && last == "mirror":
			g.deletes = g.deletes || gitTrue(value)
		case section == "remote" && len(parts) >= 3 && last == "push":
			g.plus = g.plus || strings.HasPrefix(value, "+")
			g.deletes = g.deletes || strings.HasPrefix(value, ":") && len(value) > 1
		case section == "alias" && len(parts) == 2 && !strings.HasPrefix(value, "!"):
			var words []arg
			for _, w := range strings.Fields(value) {
				words = append(words, arg{value: w, known: true})
			}
			if len(words) > 0 {
				g.aliases[parts[1]] = words
			}
		}
	}
	return g
}

// gitTrue reads a git boolean as true: no value, true, yes, on or a number other than 0.
func gitTrue(v string) bool {
	switch strings.ToLower(v) {
	case "", "true", "yes", "on":
		return true
	case "false", "no", "off", "0":
		return false
	}
	return strings.Trim(v, "0123456789") == "" && strings.Trim(v, "0") != ""
}

// fileReaders print or copy the files they are given.
var fileReaders = []string{
	"cat", "less", "more", "head", "tail", "base64", "xxd", "od", "strings", "hexdump",
	"tac", "nl", "rev", "sort", "uniq", "cut", "fold", "fmt", "column", "pr", "paste", "comm", "join",
	"diff", "sdiff", "cmp", "bat", "batcat", "view", "zcat",
}

// filter is how a program that takes a pattern or a program before its files reads options.
type filter struct {
	withValue  string   // short options that take a value
	script     string   // short options that give the pattern or program, so no operand does
	long       []string // long options that take the next word as their value
	scriptLong []string // long options that give the pattern or program
}

// filters read files after a pattern or program: grep, sed, awk and their kin.
var filters = func() map[string]*filter {
	grep := &filter{withValue: "efmABCdD", script: "ef",
		long:       []string{"--regexp", "--file", "--max-count", "--after-context", "--before-context", "--context", "--include", "--exclude", "--exclude-dir", "--label"},
		scriptLong: []string{"--regexp", "--file"}}
	rg := &filter{withValue: "efmABCgtTjM", script: "ef",
		long:       []string{"--regexp", "--file", "--max-count", "--after-context", "--before-context", "--context", "--glob", "--type", "--type-not", "--threads"},
		scriptLong: []string{"--regexp", "--file"}}
	sed := &filter{withValue: "efl", script: "ef", long: []string{"--expression", "--file", "--line-length"},
		scriptLong: []string{"--expression", "--file"}}
	awk := &filter{withValue: "fvF", script: "f", long: []string{"--file", "--assign", "--field-separator"},
		scriptLong: []string{"--file"}}
	return map[string]*filter{"grep": grep, "egrep": grep, "fgrep": grep, "rg": rg,
		"sed": sed, "gsed": sed, "awk": awk, "gawk": awk, "mawk": awk, "nawk": awk}
}()

// filterFiles returns the operands of a filter that name files: all of them when an option
// gave the pattern or program, else all but the first.
func filterFiles(rest []arg, f *filter) []arg {
	var operands []arg
	given := false
	for i := 0; i < len(rest); i++ {
		s := rest[i].text()
		switch {
		case s == "--":
			operands = append(operands, rest[i+1:]...)
			i = len(rest)
		case strings.HasPrefix(s, "--"):
			name, _, eq := strings.Cut(s, "=")
			given = given || slices.Contains(f.scriptLong, name)
			if !eq && slices.Contains(f.long, name) {
				i++
			}
		case strings.HasPrefix(s, "-") && len(s) > 1:
			for j := 1; j < len(s); j++ {
				given = given || strings.IndexByte(f.script, s[j]) >= 0
				if strings.IndexByte(f.withValue, s[j]) >= 0 {
					if j == len(s)-1 {
						i++ // the value is the next word
					}
					break
				}
			}
		default:
			operands = append(operands, rest[i])
		}
	}
	if !given && len(operands) > 0 {
		operands = operands[1:]
	}
	return operands
}
