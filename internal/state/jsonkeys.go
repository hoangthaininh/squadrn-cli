package state

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
)

// A key of a JSON file is a dotted path to a value, such as "sandbox.enabled", or one
// element of a list, the path then the element as JSON in brackets:
// permissions.deny["Read(.env*)"]. The manifest tracks each one, so squadrn never touches
// what the user added next to it (spec "Khóa settings.json do sync quản lý").

// ElementKey names one element of the list at path; element is its JSON encoding.
func ElementKey(path string, element []byte) string {
	return path + "[" + string(canonical(element)) + "]"
}

// keyLabel is the path of key without the element, for display.
func keyLabel(key string) string {
	if path, _, ok := splitElement(key); ok {
		return path
	}
	return key
}

// splitElement splits a list-element key into its path and the element's JSON.
func splitElement(key string) (path string, element []byte, ok bool) {
	i := strings.IndexByte(key, '[')
	if i <= 0 || !strings.HasSuffix(key, "]") {
		return "", nil, false
	}
	return key[:i], []byte(key[i+1 : len(key)-1]), true
}

// jsonDoc is a JSON object read from a file, numbers kept as written.
type jsonDoc map[string]any

// parseDoc reads a JSON object; empty input is an empty object. The error is a catalog
// sentence, the reason of config.invalid.
func parseDoc(b []byte) (jsonDoc, error) {
	if len(bytes.TrimSpace(b)) == 0 {
		return jsonDoc{}, nil
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		var syntax *json.SyntaxError
		if errors.As(err, &syntax) {
			return nil, errors.New(msg.Text("json.syntax", map[string]string{"offset": strconv.FormatInt(syntax.Offset, 10)}))
		}
		return nil, errors.New(msg.Text("json.truncated", nil))
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New(msg.Text("json.trailing", nil))
	}
	obj, ok := v.(map[string]any)
	if !ok {
		return nil, errors.New(msg.Text("json.not_object", nil))
	}
	return obj, nil
}

// encode writes the document with sorted keys, two-space indent and a final newline.
func (d jsonDoc) encode() []byte {
	return encodeJSON(map[string]any(d), true)
}

func encodeJSON(v any, indent bool) []byte {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if indent {
		enc.SetIndent("", "  ")
	}
	if err := enc.Encode(v); err != nil {
		panic("state: " + err.Error()) // only values decoded from JSON
	}
	if !indent {
		return bytes.TrimSuffix(buf.Bytes(), []byte("\n"))
	}
	return buf.Bytes()
}

// canonical re-encodes a JSON value compactly with sorted keys, so equal values compare
// and hash equal whatever their layout. Input that is not JSON is returned as is.
func canonical(b []byte) []byte {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return b
	}
	return encodeJSON(v, false)
}

// valueHash is the hash of a value as the manifest records it.
func valueHash(v any) string { return hashOf(encodeJSON(v, false)) }

// lookup finds the value at a dotted path. present is false when the key is missing. ok is
// false when something on the way is not an object: the user owns that structure.
func (d jsonDoc) lookup(path string) (v any, present, ok bool) {
	parts := strings.Split(path, ".")
	cur := map[string]any(d)
	for i, part := range parts {
		next, found := cur[part]
		if !found {
			return nil, false, true
		}
		if i == len(parts)-1 {
			return next, true, true
		}
		obj, isObj := next.(map[string]any)
		if !isObj {
			return nil, false, false
		}
		cur = obj
	}
	return nil, false, true
}

// set stores v at path, making the objects on the way. lookup has checked them.
func (d jsonDoc) set(path string, v any) {
	parts := strings.Split(path, ".")
	cur := map[string]any(d)
	for _, part := range parts[:len(parts)-1] {
		next, ok := cur[part].(map[string]any)
		if !ok {
			next = map[string]any{}
			cur[part] = next
		}
		cur = next
	}
	cur[parts[len(parts)-1]] = v
}

// remove deletes the key at path and every object it leaves empty on the way up.
func (d jsonDoc) remove(path string) {
	parts := strings.Split(path, ".")
	chain := []map[string]any{d}
	for _, part := range parts[:len(parts)-1] {
		next, ok := chain[len(chain)-1][part].(map[string]any)
		if !ok {
			return
		}
		chain = append(chain, next)
	}
	delete(chain[len(chain)-1], parts[len(parts)-1])
	for i := len(chain) - 1; i > 0 && len(chain[i]) == 0; i-- {
		delete(chain[i-1], parts[i-1])
	}
}

// keyState is what a document holds for one key: whether the key is there and the hash of
// its value, or for an element, whether the list holds it. owned is false when the shape
// around the key is not what squadrn writes, such as a string where a list should be.
type keyState struct {
	present bool
	hash    string
	owned   bool
}

func (d jsonDoc) state(key string) keyState {
	if path, element, ok := splitElement(key); ok {
		v, present, ok := d.lookup(path)
		if !ok {
			return keyState{}
		}
		if !present {
			return keyState{owned: true}
		}
		list, isList := v.([]any)
		if !isList {
			return keyState{}
		}
		want := canonical(element)
		for _, e := range list {
			if bytes.Equal(encodeJSON(e, false), want) {
				return keyState{present: true, hash: hashOf(want), owned: true}
			}
		}
		return keyState{owned: true}
	}
	v, present, ok := d.lookup(key)
	if !ok {
		return keyState{}
	}
	if !present {
		return keyState{owned: true}
	}
	return keyState{present: true, hash: valueHash(v), owned: true}
}

// put writes value (JSON) for key: the value itself, or the element added to its list.
func (d jsonDoc) put(key string, value []byte) {
	if path, element, ok := splitElement(key); ok {
		v, _, _ := d.lookup(path)
		list, _ := v.([]any)
		d.set(path, append(slices.Clone(list), decodeValue(element)))
		return
	}
	d.set(key, decodeValue(value))
}

// drop removes key: the value, or the element from its list, and the list when empty.
func (d jsonDoc) drop(key string) {
	if path, element, ok := splitElement(key); ok {
		v, _, _ := d.lookup(path)
		list, _ := v.([]any)
		want := canonical(element)
		i := slices.IndexFunc(list, func(e any) bool { return bytes.Equal(encodeJSON(e, false), want) })
		if i < 0 {
			return
		}
		list = slices.Delete(slices.Clone(list), i, i+1)
		if len(list) == 0 {
			d.remove(path)
			return
		}
		d.set(path, list)
		return
	}
	d.remove(key)
}

func decodeValue(b []byte) any {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		panic("state: a planned JSON value is invalid: " + err.Error()) // adapters marshal it
	}
	return v
}
