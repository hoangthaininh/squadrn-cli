package state

import "github.com/hoangthaininh/squadrn-cli/internal/msg"

// IOError reports a failed file operation as state.io_failed: action is a catalog verb such
// as msg.Text("io.write", nil), path the file, and the reason the system's own wording
// ("permission denied", "no space left on device"). An error that already has a code is
// returned as it is. It is msg.IOError, kept here as the spec's contract names it.
func IOError(action, path string, err error) error { return msg.IOError(action, path, err) }

func readErr(path string, err error) error   { return IOError(msg.Text("io.read", nil), path, err) }
func writeErr(path string, err error) error  { return IOError(msg.Text("io.write", nil), path, err) }
func deleteErr(path string, err error) error { return IOError(msg.Text("io.delete", nil), path, err) }
func createErr(path string, err error) error { return IOError(msg.Text("io.create", nil), path, err) }
