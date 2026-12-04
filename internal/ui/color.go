package ui

import "os"

// style is an SGR parameter: only the 8 basic ANSI colors, bold and dim, which follow the
// user's terminal palette and read on dark and light backgrounds alike.
type style string

const (
	red    style = "31"
	green  style = "32"
	yellow style = "33"
	cyan   style = "36"
	bold   style = "1"
	dim    style = "2"
)

func paint(on bool, s style, text string) string {
	if !on || text == "" {
		return text
	}
	return "\x1b[" + string(s) + "m" + text + "\x1b[0m"
}

// ColorEnabled decides color for one stream: --color always|never first, then
// CLICOLOR_FORCE (set and not "0") turns it on, then NO_COLOR (set and not empty) turns it
// off, then TERM=dumb turns it off, then a stream that is not a terminal has none.
func ColorEnabled(f *os.File, flag string, getenv func(string) string) bool {
	return colorEnabled(isTerminal(f), flag, getenv)
}

func colorEnabled(tty bool, flag string, getenv func(string) string) bool {
	switch flag {
	case "always":
		return true
	case "never":
		return false
	}
	if v := getenv("CLICOLOR_FORCE"); v != "" && v != "0" {
		return true
	}
	if getenv("NO_COLOR") != "" {
		return false
	}
	if getenv("TERM") == "dumb" {
		return false
	}
	return tty
}
