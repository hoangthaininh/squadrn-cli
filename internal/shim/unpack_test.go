package shim

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

func TestUnpack_ConcurrentShimsLeaveOneWholeCopy(t *testing.T) {
	dirs := xdg.Dirs{Data: t.TempDir()}
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for range 8 {
		wg.Go(func() { errs <- Unpack(dirs, "2.0.0") })
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("Unpack() = %v", err)
		}
	}
	core := filepath.Join(dirs.Data, "core")
	entries, err := os.ReadDir(core)
	if err != nil || len(entries) != 1 || entries[0].Name() != "2.0.0" {
		t.Fatalf("core holds %v (%v), want only 2.0.0 and no temporary folder", entries, err)
	}
	manifest := filepath.Join(agent.CoreDir(dirs, "2.0.0"), "squadrn-core", ".claude-plugin", "plugin.json")
	if b, err := os.ReadFile(manifest); err != nil || len(b) == 0 {
		t.Fatalf("plugin.json = %q, %v", b, err)
	}
	if err := Unpack(dirs, "2.0.0"); err != nil {
		t.Fatalf("Unpack() of a present version = %v", err)
	}
}

func TestUnpack_FailureIsCoreMissing(t *testing.T) {
	data := t.TempDir()
	if err := os.WriteFile(filepath.Join(data, "core"), nil, 0o600); err != nil { // a file blocks the folder
		t.Fatal(err)
	}
	err := Unpack(xdg.Dirs{Data: data}, "2.0.0")
	var e *msg.Error
	if !errors.As(err, &e) || e.Code != "state.core_missing" || e.Args["version"] != "2.0.0" {
		t.Fatalf("Unpack() = %v", err)
	}
}

func TestUnpack_BadSourceLeavesNoTemporaryFolder(t *testing.T) {
	dirs := xdg.Dirs{Data: t.TempDir()}
	bad := fstest.MapFS{"squadrn-core/a": &fstest.MapFile{Data: []byte("x")}, "squadrn-core/b": &fstest.MapFile{Mode: fs.ModeSymlink}}
	if err := unpack(dirs, "3.0.0", errFS{bad}); err == nil {
		t.Fatal("unpack() of a failing source succeeded")
	}
	entries, _ := os.ReadDir(filepath.Join(dirs.Data, "core"))
	if len(entries) != 0 {
		t.Fatalf("core holds %v after a failure", entries)
	}
}

// errFS fails to read one file, as a broken embed never would, to reach the error path.
type errFS struct{ fstest.MapFS }

func (e errFS) Open(name string) (fs.File, error) {
	if name == "squadrn-core/b" {
		return nil, fs.ErrPermission
	}
	return e.MapFS.Open(name)
}
