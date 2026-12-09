package cli

import (
	"encoding/json"
	"testing"
)

const wrapperKey = vscodeWrapperKey

func TestJSONC_SetKeepsComments(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"empty file", "", "{\n  \"" + wrapperKey + "\": \"/w\"\n}\n"},
		{"empty object", "{}", "{\n  \"" + wrapperKey + "\": \"/w\"\n}"},
		{
			"comments and no trailing comma",
			"// mine\n{\n    \"editor.fontSize\": 14 /* big */\n}\n",
			"// mine\n{\n    \"editor.fontSize\": 14,\n    \"" + wrapperKey + "\": \"/w\" /* big */\n}\n",
		},
		{
			"trailing comma",
			"{\n  \"a\": [1, {\"b\": \"}\"}],\n}\n",
			"{\n  \"a\": [1, {\"b\": \"}\"}],\n  \"" + wrapperKey + "\": \"/w\",\n}\n",
		},
		{
			"existing key replaced in place",
			"{\n  \"" + wrapperKey + "\": \"/old\", // set by me\n  \"x\": 1\n}",
			"{\n  \"" + wrapperKey + "\": \"/w\", // set by me\n  \"x\": 1\n}",
		},
	}
	for _, c := range cases {
		got, err := jsoncSet(c.in, wrapperKey, `"/w"`)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
		if v, ok, err := jsoncGet(got, wrapperKey); err != nil || !ok || v != `"/w"` {
			t.Errorf("%s: get = %q, %v, %v", c.name, v, ok, err)
		}
	}
}

func TestJSONC_RemoveRestores(t *testing.T) {
	for _, in := range []string{
		"// mine\n{\n    \"editor.fontSize\": 14 /* big */\n}\n",
		"{\n  \"a\": [1, {\"b\": \"}\"}],\n}\n",
		"{\n  \"a\": 1,\n  \"b\": 2\n}\n",
	} {
		set, err := jsoncSet(in, wrapperKey, `"/w"`)
		if err != nil {
			t.Fatal(err)
		}
		got, removed, err := jsoncRemove(set, wrapperKey)
		if err != nil || !removed {
			t.Fatalf("remove: %v %v", removed, err)
		}
		if got != in {
			t.Errorf("remove after set:\n got %q\nwant %q", got, in)
		}
	}
}

func TestJSONC_RejectsWhatItCannotRead(t *testing.T) {
	for _, in := range []string{"[]", "{", `{"a" 1}`, "{\"a\": 1} x", "{/* open"} {
		if _, err := jsoncSet(in, "k", "1"); err == nil {
			t.Errorf("%q: no error", in)
		}
	}
}

func FuzzJSONC_SetGivesValidJSONForValidJSON(f *testing.F) {
	f.Add(`{"a": 1}`)
	f.Add(`{}`)
	f.Add(`{"a": {"b": [1, "x"]}, "c": null}`)
	f.Fuzz(func(t *testing.T, in string) {
		var v map[string]any
		if json.Unmarshal([]byte(in), &v) != nil || v == nil {
			return
		}
		out, err := jsoncSet(in, wrapperKey, `"/w"`)
		if err != nil {
			t.Fatalf("%q: %v", in, err)
		}
		var got map[string]any
		if err := json.Unmarshal([]byte(out), &got); err != nil {
			t.Fatalf("%q gave invalid JSON %q: %v", in, out, err)
		}
		if got[wrapperKey] != "/w" {
			t.Fatalf("%q: key not set in %q", in, out)
		}
	})
}
