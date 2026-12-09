package config

import (
	"errors"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strconv"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/state"
)

// Key is one top-level string key of config.toml that Set writes.
type Key struct{ Name, Value string }

// Set writes top-level string keys into config.toml and keeps every other byte: a key the
// file already has is replaced on its own line; a new one goes before the first table, as
// TOML wants. The user edits this file too, so it is never written from a Config.
func Set(path string, keys ...Key) error {
	data, err := os.ReadFile(path) //nolint:gosec // the config path is the user's own configuration
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return msg.IOError(msg.Text("io.read", nil), path, err)
	}
	for _, k := range keys {
		data = setKey(data, k)
	}
	return state.WriteAtomic(path, data, 0o600)
}

var tableHeader = regexp.MustCompile(`(?m)^[ \t]*\[`)

func setKey(data []byte, k Key) []byte {
	line := []byte(k.Name + " = " + strconv.Quote(k.Value))
	top := data
	if loc := tableHeader.FindIndex(data); loc != nil {
		top = data[:loc[0]]
	}
	existing := regexp.MustCompile(`(?m)^[ \t]*` + regexp.QuoteMeta(k.Name) + `[ \t]*=.*$`)
	if loc := existing.FindIndex(top); loc != nil {
		return slices.Concat(data[:loc[0]], line, data[loc[1]:])
	}
	at := len(top)
	insert := slices.Concat(line, []byte{'\n'})
	if at > 0 && data[at-1] != '\n' {
		insert = append([]byte{'\n'}, insert...)
	}
	if at < len(data) {
		insert = append(insert, '\n')
	}
	return slices.Concat(data[:at], insert, data[at:])
}
