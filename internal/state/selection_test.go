package state

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
)

func TestSelection_RoundTripAndRemove(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	sel, err := ReadSelection(dir)
	if err != nil || len(sel) != 0 {
		t.Fatalf("no file: %v, %v", sel, err)
	}
	if err := WriteSelection(dir, Selection{"acme": {"claude": "spare-claude"}, "home": {}}); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(SelectionPath(dir))
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("selection file: %v, %v", fi, err)
	}
	sel, err = ReadSelection(dir)
	if err != nil || sel["acme"]["claude"] != "spare-claude" || len(sel) != 1 {
		t.Fatalf("read back %v, %v", sel, err)
	}
	if err := WriteSelection(dir, Selection{"acme": {}}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(SelectionPath(dir)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("an empty selection keeps the file: %v", err)
	}
	if err := WriteSelection(dir, nil); err != nil {
		t.Errorf("removing a missing file: %v", err)
	}
}

func TestReadSelection_InvalidFile(t *testing.T) {
	dir := t.TempDir()
	for _, content := range []string{"{not json", `{"acme": "spare-claude"}`} {
		if err := os.WriteFile(SelectionPath(dir), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		var e *msg.Error
		if _, err := ReadSelection(dir); !errors.As(err, &e) || e.Code != "state.invalid" {
			t.Errorf("%s: %v, want state.invalid", content, err)
		}
	}
}
