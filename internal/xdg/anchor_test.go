package xdg

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// install lays out a squadrn install under root with one Claude account and returns its
// home, dirs and account folder.
func install(t *testing.T, root string) (string, Dirs, string) {
	t.Helper()
	home := filepath.Join(root, "home")
	dirs := DirsFor(home, func(string) string { return "" })
	acct := filepath.Join(dirs.Data, "accounts", "claude", "work")
	if err := os.MkdirAll(acct, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dirs.Data, AnchorFile), AnchorFor(home, dirs).Marshal(), 0o600); err != nil {
		t.Fatal(err)
	}
	return home, dirs, acct
}

func mapEnv(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestSession_FindsInstallThroughAccount(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	home, dirs, acct := install(t, root)
	other := filepath.Join(root, "eval-home")
	for _, tc := range []struct {
		name string
		env  map[string]string
	}{
		{"claude account", map[string]string{"HOME": other, "CLAUDE_CONFIG_DIR": acct}},
		{"trailing slash", map[string]string{"HOME": other, "CLAUDE_CONFIG_DIR": acct + "/"}},
		{"codex account", map[string]string{"HOME": other, "CODEX_HOME": filepath.Join(dirs.Data, "accounts", "codex", "x")}},
		{"no HOME at all", map[string]string{"CLAUDE_CONFIG_DIR": acct}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gotHome, gotDirs, err := Session(mapEnv(tc.env))
			if err != nil || gotHome != home || gotDirs != dirs {
				t.Fatalf("Session = %q, %+v, %v; want %q, %+v", gotHome, gotDirs, err, home, dirs)
			}
		})
	}
}

func TestSession_FallsBackToHome(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	_, dirs, acct := install(t, root)
	other := filepath.Join(root, "eval-home")
	want := DirsFor(other, func(string) string { return "" })
	anchor := filepath.Join(dirs.Data, AnchorFile)
	for _, tc := range []struct {
		name  string
		env   map[string]string
		setup func(t *testing.T)
	}{
		{"no account variable", map[string]string{"HOME": other}, nil},
		{"relative account", map[string]string{"HOME": other, "CLAUDE_CONFIG_DIR": "accounts/claude/work"}, nil},
		{"not an account folder", map[string]string{"HOME": other, "CLAUDE_CONFIG_DIR": filepath.Join(dirs.Data, "workspaces", "claude", "work")}, nil},
		{"unknown agent", map[string]string{"HOME": other, "CLAUDE_CONFIG_DIR": filepath.Join(dirs.Data, "accounts", "gemini", "work")}, nil},
		{"group can write", map[string]string{"HOME": other, "CLAUDE_CONFIG_DIR": acct}, func(t *testing.T) {
			if err := os.Chmod(anchor, 0o620); err != nil { //nolint:gosec // the test needs a group-writable file
				t.Fatal(err)
			}
		}},
		{"records another data folder", map[string]string{"HOME": other, "CLAUDE_CONFIG_DIR": acct}, func(t *testing.T) {
			a := AnchorFor(other, want)
			if err := os.WriteFile(anchor, a.Marshal(), 0o600); err != nil {
				t.Fatal(err)
			}
		}},
		{"unknown key", map[string]string{"HOME": other, "CLAUDE_CONFIG_DIR": acct}, func(t *testing.T) {
			if err := os.WriteFile(anchor, []byte(`{"schema":1,"home":"/h","config":"/c","data":"`+dirs.Data+`","state":"/s","extra":1}`), 0o600); err != nil {
				t.Fatal(err)
			}
		}},
		{"newer schema", map[string]string{"HOME": other, "CLAUDE_CONFIG_DIR": acct}, func(t *testing.T) {
			if err := os.WriteFile(anchor, []byte(`{"schema":2,"home":"/h","config":"/c","data":"`+dirs.Data+`","state":"/s"}`), 0o600); err != nil {
				t.Fatal(err)
			}
		}},
		{"relative path inside", map[string]string{"HOME": other, "CLAUDE_CONFIG_DIR": acct}, func(t *testing.T) {
			if err := os.WriteFile(anchor, []byte(`{"schema":1,"home":"h","config":"/c","data":"`+dirs.Data+`","state":"/s"}`), 0o600); err != nil {
				t.Fatal(err)
			}
		}},
		{"a link", map[string]string{"HOME": other, "CLAUDE_CONFIG_DIR": acct}, func(t *testing.T) {
			target := filepath.Join(root, "elsewhere.json")
			if err := os.Rename(anchor, target); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, anchor); err != nil {
				t.Fatal(err)
			}
		}},
		{"missing", map[string]string{"HOME": other, "CLAUDE_CONFIG_DIR": acct}, func(t *testing.T) {
			if err := os.Remove(anchor); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_ = os.Remove(anchor)
			_ = os.Remove(filepath.Join(root, "elsewhere.json"))
			if err := os.WriteFile(anchor, AnchorFor(filepath.Join(root, "home"), dirs).Marshal(), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(anchor, 0o600); err != nil {
				t.Fatal(err)
			}
			if tc.setup != nil {
				tc.setup(t)
			}
			gotHome, gotDirs, err := Session(mapEnv(tc.env))
			if err != nil || gotHome != other || gotDirs != want {
				t.Fatalf("Session = %q, %+v, %v; want %q, %+v", gotHome, gotDirs, err, other, want)
			}
		})
	}
}

func TestSession_NoHomeNoAnchor(t *testing.T) {
	if _, _, err := Session(mapEnv(nil)); !errors.Is(err, ErrNoHome) {
		t.Fatalf("err = %v, want ErrNoHome", err)
	}
}
