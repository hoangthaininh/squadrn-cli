package agent

import (
	"os"

	"golang.org/x/sys/unix"
)

// Hidden reports whether path is there but may not be read, as a sign-in file in the sandbox of a
// Claude Code session: the agent then says that nobody is signed in (ADR 0088). On Linux the
// sandbox puts a device in its place, which even looks readable; elsewhere the access is refused.
// The file is never opened.
func Hidden(path string) bool {
	fi, err := os.Stat(path)
	if err != nil {
		return os.IsPermission(err)
	}
	return !fi.Mode().IsRegular() || unix.Access(path, unix.R_OK) != nil
}
