package profile

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/state"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

// AppendTable appends table to the end of the profile at path, keeping every byte before it,
// comments included. The new content is validated before anything is written, so the file
// on disk is never left invalid: an invalid result is returned as *ValidationError and the
// file is untouched. A profile that is a symlink, as in a dotfiles repository, is written
// through the link. A file saved by someone else while the table was being checked is
// state.file_changed and left as it is. The write itself is atomic.
func AppendTable(path, table string) error {
	home, err := xdg.Home(os.Getenv)
	if err != nil {
		return msg.New("state.no_home", nil)
	}
	target, err := filepath.EvalSymlinks(path)
	if errors.Is(err, fs.ErrNotExist) {
		return msg.New("profile.not_found", map[string]string{"path": path})
	}
	if err != nil {
		return state.IOError(msg.Text("io.read", nil), path, err)
	}
	old, mode, err := readWithMode(target)
	if err != nil {
		return state.IOError(msg.Text("io.read", nil), path, err)
	}
	b := appended(old, table)
	if _, err := parse(b, home); err != nil {
		return err
	}
	afterValidate()
	// Validation resolves every workspace directory; check the file is still the one read.
	if now, _, err := readWithMode(target); err != nil || !bytes.Equal(now, old) {
		return msg.New("state.file_changed", map[string]string{"path": path})
	}
	return state.WriteAtomic(target, b, mode)
}

// afterValidate lets a test save the file between validation and the write.
var afterValidate = func() {}

// readWithMode reads a file and its permission bits from one open file.
func readWithMode(path string) ([]byte, fs.FileMode, error) {
	f, err := os.Open(path) //nolint:gosec // the profile path comes from squadrn's own config
	if err != nil {
		return nil, 0, err
	}
	defer f.Close() //nolint:errcheck // read only
	fi, err := f.Stat()
	if err != nil {
		return nil, 0, err
	}
	b, err := io.ReadAll(f)
	return b, fi.Mode().Perm(), err
}

// appended returns old followed by table, separated by one blank line.
func appended(old []byte, table string) []byte {
	var b strings.Builder
	b.Write(old)
	if len(old) > 0 {
		if old[len(old)-1] != '\n' {
			b.WriteByte('\n')
		}
		if !strings.HasSuffix(b.String(), "\n\n") {
			b.WriteByte('\n')
		}
	}
	b.WriteString(strings.Trim(table, "\n") + "\n")
	return []byte(b.String())
}
