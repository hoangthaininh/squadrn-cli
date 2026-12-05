package shim

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
)

// CommandsFile is where sync stores the subcommands listed by each agent's --help, as
// {"claude": [...], "codex": [...]}, so a subcommand newer than compat still keeps its
// arguments. It is not the manifest; the shim reads it only when it must.
const CommandsFile = "agent-commands.json"

const maxCommandsFile = 1 << 20

func cachedCommands(stateDir, name string) []string {
	f, err := os.Open(filepath.Join(stateDir, CommandsFile)) //nolint:gosec // squadrn's own state file
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()
	var m map[string][]string
	if err := json.NewDecoder(io.LimitReader(f, maxCommandsFile)).Decode(&m); err != nil {
		return nil // a broken cache only loses the newest subcommands
	}
	return m[name]
}
