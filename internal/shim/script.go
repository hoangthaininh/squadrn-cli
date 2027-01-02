package shim

import (
	"bytes"
	"strings"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

// scriptMark is the second line of every shim script, which tells one from an agent.
const scriptMark = "# squadrn shim"

// Script is what the file called agent in shimDir holds: it starts the shim of binary, and says so when
// that is gone. A link to a binary that is gone is passed over by every shell, and the next claude on
// PATH runs, on another account (ADR 0091).
func Script(agent, binary, shimDir, home string) []byte {
	lines := []string{
		msg.Text("shim.gone", map[string]string{"path": msg.Escape(xdg.Abbreviate(binary, home)), "agent": agent}),
		"  " + msg.Text("shim.gone_why", map[string]string{"agent": agent}),
		"  " + msg.Text("shim.gone_fix", map[string]string{"command": "rm -r " + word(shimDir, home)}),
	}
	for i, l := range lines {
		lines[i] = shellQuote(l)
	}
	q := shellQuote(binary)
	return []byte("#!/bin/sh\n" + scriptMark + "\n" +
		"[ -x " + q + " ] && exec " + q + " internal shim " + agent + ` "$@"` + "\n" +
		`printf '%s\n' ` + strings.Join(lines, " ") + " >&2\nexit 127\n")
}

// word is path for a command the user copies: with ~ when nothing in it needs quotes.
func word(path, home string) string {
	short := xdg.Abbreviate(path, home)
	if strings.Trim(short, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_./~@:+=,") == "" {
		return short
	}
	return shellQuote(path)
}

// isScript reports whether a file that starts with head is a shim script of any squadrn
// home: an agent found on PATH must never be one.
func isScript(head []byte) bool {
	return bytes.HasPrefix(head, []byte("#!/bin/sh\n"+scriptMark+"\n"))
}

// Called is the agent args run the shim for, as a shim script does, and the arguments of the agent.
func Called(args []string) (agent string, rest []string, ok bool) {
	if len(args) < 3 || args[0] != "internal" || args[1] != "shim" {
		return "", nil, false
	}
	return args[2], args[3:], true
}
