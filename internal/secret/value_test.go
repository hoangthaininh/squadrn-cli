package secret

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"testing"
)

const sentinel = "sk-test-SENTINEL-4f1d"

func TestValue_NeverFormatsItsBytes(t *testing.T) {
	v := newValue([]byte(sentinel))
	type holder struct {
		Exported Value
		hidden   Value
		Ptr      *Value
	}
	h := holder{Exported: v, hidden: v, Ptr: &v}
	var outputs []string
	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%X", "%d", "%T"} {
		outputs = append(outputs, fmt.Sprintf(verb, v), fmt.Sprintf(verb, &v), fmt.Sprintf(verb, h), fmt.Sprintf(verb, []Value{v}), fmt.Sprintf(verb, map[string]Value{"k": v}))
	}
	outputs = append(outputs, fmt.Sprint(v), fmt.Sprintln(v, h), v.String(), v.GoString())
	if b, err := json.Marshal(h); err != nil {
		t.Fatal(err)
	} else {
		outputs = append(outputs, string(b))
	}
	if b, err := v.MarshalText(); err != nil {
		t.Fatal(err)
	} else {
		outputs = append(outputs, string(b))
	}
	var logged bytes.Buffer
	slog.New(slog.NewJSONHandler(&logged, nil)).Info("x", "key", v, "holder", h)
	slog.New(slog.NewTextHandler(&logged, nil)).Info("x", "key", v)
	outputs = append(outputs, logged.String())

	for _, out := range outputs {
		if strings.Contains(out, sentinel) || strings.Contains(out, fmt.Sprintf("%x", sentinel)) || strings.Contains(out, "115 107") {
			t.Fatalf("a value leaked: %s", out)
		}
	}
	if got := fmt.Sprintf("%v|%+v|%s", v, v, v); got != "[redacted]|[redacted]|[redacted]" {
		t.Errorf("formatted value = %q", got)
	}
}

func TestValue_RevealAndWipe(t *testing.T) {
	v := newValue([]byte(sentinel))
	if string(v.Reveal()) != sentinel {
		t.Fatalf("Reveal() = %q", v.Reveal())
	}
	alias := v
	v.Wipe()
	if alias.Reveal() != nil || v.Reveal() != nil {
		t.Fatal("Wipe left the value readable through a copy")
	}
	var zero Value
	zero.Wipe()
	if zero.Reveal() != nil || zero.String() != "[redacted]" {
		t.Fatal("the zero Value is not empty")
	}
}
