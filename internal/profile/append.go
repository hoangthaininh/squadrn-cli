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

// AppendTable appends table to the end of the profile at path and keeps every byte before
// it, comments and order included. The whole new content is validated first: an invalid
// result returns its *ValidationError and leaves the file untouched. The write is atomic and
// goes through a symlink to its target with the target's mode; a file saved while the new
// content was being validated is left as it is, with state.file_changed. getenv gives HOME,
// which expands "~" in workspace directories.
func AppendTable(path, table string, getenv func(string) string) error {
	home, err := xdg.Home(getenv)
	if err != nil {
		return msg.New("state.no_home", nil)
	}
	target, err := filepath.EvalSymlinks(path)
	if errors.Is(err, fs.ErrNotExist) {
		return msg.New("profile.not_found", map[string]string{"path": path})
	}
	if err != nil {
		return readErr(path, err)
	}
	old, mode, err := readWithMode(target)
	if err != nil {
		return readErr(path, err)
	}
	content := appended(old, table)
	if _, err := parse(content, home, nil); err != nil {
		return err
	}
	afterValidate()
	now, err := os.ReadFile(target)
	if err != nil {
		return readErr(path, err)
	}
	if !bytes.Equal(now, old) {
		return msg.New("state.file_changed", map[string]string{"path": path})
	}
	return state.WriteAtomic(target, content, mode)
}

// CheckAppend validates the profile at path as AppendTable would leave it, without writing:
// a dry run and the question before appending show only a table that can be appended.
func CheckAppend(path, table string, getenv func(string) string) error {
	home, err := xdg.Home(getenv)
	if err != nil {
		return msg.New("state.no_home", nil)
	}
	old, err := os.ReadFile(path) //nolint:gosec // the profile path comes from squadrn's own config
	if errors.Is(err, fs.ErrNotExist) {
		return msg.New("profile.not_found", map[string]string{"path": path})
	}
	if err != nil {
		return readErr(path, err)
	}
	_, err = parse(appended(old, table), home, nil)
	return err
}

// readWithMode reads a file and its permission bits from one open file, so both describe
// the same file even if it is replaced meanwhile.
func readWithMode(path string) ([]byte, fs.FileMode, error) {
	f, err := os.Open(path) //nolint:gosec // the profile path comes from squadrn's own config
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return nil, 0, err
	}
	b, err := io.ReadAll(f)
	return b, info.Mode().Perm(), err
}

// afterValidate lets tests save the file while AppendTable is between reading and writing.
var afterValidate = func() {}

// appended returns old followed by table, separated by one blank line and ending in a newline.
func appended(old []byte, table string) []byte {
	table = strings.TrimLeft(table, "\n")
	if !strings.HasSuffix(table, "\n") {
		table += "\n"
	}
	out := bytes.Clone(old)
	if len(out) > 0 {
		if !bytes.HasSuffix(out, []byte("\n")) {
			out = append(out, '\n')
		}
		if !bytes.HasSuffix(out, []byte("\n\n")) {
			out = append(out, '\n')
		}
	}
	return append(out, table...)
}

func readErr(path string, err error) error {
	return state.IOError(msg.Text("io.read", nil), path, err)
}
