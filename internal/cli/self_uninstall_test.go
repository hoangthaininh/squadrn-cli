package cli

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// TestInstalledBinary: uninstall deletes what install.sh put in place, the binary and its
// sqd link, and nothing of another installer or another program.
func TestInstalledBinary(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "squadrn")
	if err := os.WriteFile(exe, []byte("bin"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("squadrn", filepath.Join(dir, "sqd")); err != nil {
		t.Fatal(err)
	}
	if got, want := installedBinary(methodInstaller, exe, dir), []string{filepath.Join(dir, "sqd"), exe}; !slices.Equal(got, want) {
		t.Errorf("installer = %v, want %v", got, want)
	}
	for _, method := range []string{methodHomebrew, methodSource} {
		if got := installedBinary(method, exe, dir); got != nil {
			t.Errorf("%s = %v, want nothing", method, got)
		}
	}
	// An sqd that is another program, or a link to one, stays.
	other := t.TempDir()
	exe2 := filepath.Join(other, "squadrn")
	if err := os.WriteFile(exe2, []byte("bin"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(exe, filepath.Join(other, "sqd")); err != nil {
		t.Fatal(err)
	}
	if got := installedBinary(methodInstaller, exe2, other); !slices.Equal(got, []string{exe2}) {
		t.Errorf("with a foreign sqd link = %v", got)
	}
	// A release binary somewhere install.sh did not put it, such as a package or a copy in
	// /usr/local/bin, belongs to whoever put it there.
	if got := installedBinary(methodInstaller, exe, t.TempDir()); got != nil {
		t.Errorf("outside the install folder = %v, want nothing", got)
	}
}

// TestInstallDir: SQUADRN_INSTALL_DIR when absolute, else ~/.local/bin; nothing at all when
// HOME is not absolute, never the relative path .local/bin.
func TestInstallDir(t *testing.T) {
	env := func(vars map[string]string) func(string) string {
		return func(k string) string { return vars[k] }
	}
	tests := []struct {
		vars map[string]string
		want string
	}{
		{map[string]string{"HOME": "/home/dev", "SQUADRN_INSTALL_DIR": "/opt/bin"}, "/opt/bin"},
		{map[string]string{"HOME": "/home/dev", "SQUADRN_INSTALL_DIR": "bin"}, "/home/dev/.local/bin"},
		{map[string]string{"HOME": "/home/dev"}, "/home/dev/.local/bin"},
		{map[string]string{"HOME": "home"}, ""},
		{map[string]string{}, ""},
	}
	for _, tt := range tests {
		if got := (&app{getenv: env(tt.vars)}).installDir(); got != tt.want {
			t.Errorf("installDir() with %v = %q, want %q", tt.vars, got, tt.want)
		}
	}
	if got := installedBinary(methodInstaller, "/home/dev/.local/bin/squadrn", ""); got != nil {
		t.Errorf("installedBinary() without an install folder = %v, want nothing", got)
	}
}

// TestRemoveState_KeepsOnlyBackups: with a backup to keep, everything else in the state
// folder goes; without, the whole folder.
func TestRemoveState_KeepsOnlyBackups(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	backup := filepath.Join(dir, "backups", "2026-12-04T10-00-00.000Z", "home", "settings.json")
	for _, path := range []string{backup, filepath.Join(dir, "manifest.json"), filepath.Join(dir, "lock"), filepath.Join(dir, "cache", "x")} {
		writeFile(t, path, "x")
	}

	if err := removeState(dir, true); err != nil {
		t.Fatal(err)
	}

	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 || entries[0].Name() != "backups" {
		t.Fatalf("state folder = %v, %v; want backups only", entries, err)
	}
	if _, err := os.Stat(backup); err != nil {
		t.Fatalf("backup gone: %v", err)
	}
	if err := removeState(dir, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(dir); err == nil {
		t.Fatal("state folder still there")
	}
	// A state folder that is gone already is not an error either way.
	if err := removeState(dir, true); err != nil {
		t.Errorf("removeState(missing, true) = %v", err)
	}
}
