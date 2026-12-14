package ui

import "strings"

// style is an SGR parameter. Status colors are the 8 basic ANSI colors, bold and dim, which
// follow the user's terminal palette and read on dark and light backgrounds alike; only the
// brand color is finer where the terminal says it can show it (brandStyle).
type style string

const (
	red    style = "31"
	green  style = "32"
	yellow style = "33"
	blue   style = "34"
	bold   style = "1"
	dim    style = "2"
)

// The brand color is neon cyan, #00F0FF (ADR 0042), in the finest form the terminal shows.
const (
	brandTrue   style = "38;2;0;240;255" // 24-bit
	brand256    style = "38;5;51"        // the nearest of the 256-color cube
	brandBright style = "96"             // bright cyan of the 16-color palette
)

// brandStyle picks the form of the brand color: 24-bit when COLORTERM is truecolor or 24bit,
// the 256-color one when TERM names 256 colors, bright cyan otherwise.
func brandStyle(getenv func(string) string) style {
	switch getenv("COLORTERM") {
	case "truecolor", "24bit":
		return brandTrue
	}
	if strings.Contains(getenv("TERM"), "256color") {
		return brand256
	}
	return brandBright
}

func paint(on bool, s style, text string) string {
	if !on || text == "" {
		return text
	}
	return "\x1b[" + string(s) + "m" + text + "\x1b[0m"
}

// colorEnabled decides color for one stream: --color always|never first, then
// CLICOLOR_FORCE (set and not "0") turns it on, then NO_COLOR (set and not empty) turns it
// off, then TERM=dumb turns it off, then a stream that is not a terminal has none.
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
