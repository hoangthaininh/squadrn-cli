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
