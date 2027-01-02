// Package session keeps the state of each Claude Code and Codex session squadrn started, one
// file per session, from their hooks, so sqd ps can list them (ADR 0047). It stores
// no prompt, message or tool input.
package session

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

// State is what a session is doing, as its last hook event tells.
type State string

// The states of a session (ADR 0047).
const (
	Working State = "working" // a prompt is being answered
	Waiting State = "waiting" // a permission prompt or a form waits for the user
	Idle    State = "idle"    // the turn ended; the session waits for a prompt
	Limited State = "limited" // the turn stopped on a rate limit
	Failed  State = "failed"  // the turn stopped on another API error
	Ended   State = "ended"   // the session exited
)

// StaleAfter is how long a session that has not ended may go without a hook event or a
// change to its transcript before sqd ps calls it stale: it probably exited without
// SessionEnd, as after kill -9.
const StaleAfter = 6 * time.Hour

// ShownAfterEnd is how long sqd ps --all lists a session that ended.
const ShownAfterEnd = 24 * time.Hour

// PruneAfter is how long the file of a session that ended or went stale is kept; sync
// deletes it after that.
const PruneAfter = 7 * 24 * time.Hour

// touchAfter is how long the same state may stand before an event writes the file again,
// so the stale check sees the session is alive without a write on every tool call.
const touchAfter = time.Minute

// Session is the stored state of one session.
type Session struct {
	ID         string    `json:"session_id"`
	Agent      string    `json:"agent"`
	Workspace  string    `json:"workspace"` // "" for sqd run --account outside a workspace
	Account    string    `json:"account"`
	Name       string    `json:"name,omitempty"`    // set with --name or /rename; "" without one
	Address    string    `json:"address,omitempty"` // where other sessions send messages; see Address
	Cwd        string    `json:"cwd"`
	Transcript string    `json:"transcript_path"`
	State      State     `json:"state"`
	Started    time.Time `json:"started"`
	Since      time.Time `json:"since"` // when State began
	Updated    time.Time `json:"updated"`
	Gate       Gate      `json:"gate,omitzero"`
}

// What came of the workspace's gate when Claude stopped (ADR 0090).
const (
	GatePassed = "passed"
	GateFailed = "failed"
	GateNotRun = "not_run" // it could not start, or took too long
)

// Gate is where the gate of the workspace stands for the last prompt.
type Gate struct {
	Result  string `json:"result,omitempty"`  // "" until Claude stops for good, or without a gate
	Tries   int    `json:"tries,omitempty"`   // how often Claude was sent back so far
	Failure string `json:"failure,omitempty"` // tells the last failure from another one
}

// GateResult is the result of the gate for the work as it is, "" while a turn runs.
func (s Session) GateResult() string {
	if s.State == Working || s.State == Waiting {
		return ""
	}
	return s.Gate.Result
}

// maxName and maxAddress bound what a record takes from a session.
const (
	maxName    = 200
	maxAddress = 1024
)

// Address is the inbox socket at path as Claude Code writes the address of a session on this
// machine, or "" for what is no path of a socket (ADR 0082).
func Address(path string) string {
	if !filepath.IsAbs(path) || len(path) > maxAddress || strings.ContainsFunc(path, unicode.IsControl) {
		return ""
	}
	return addressScheme + path
}

const addressScheme = "uds:"

// Reachable reports whether the socket of s is still there. It does not connect to it.
func (s Session) Reachable() bool {
	path, ok := strings.CutPrefix(s.Address, addressScheme)
	if !ok {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && info.Mode().Type() == fs.ModeSocket
}

// Event is the part of a hook input that moves a session from one state to another.
type Event struct {
	Name             string // hook_event_name
	NotificationType string // notification_type, for Notification
	Source           string // source, for SessionStart
	Subagent         bool   // the event comes from a subagent (agent_id is set)
	Error            string // error, for StopFailure
}

// next is the state ev leads to from old; ok is false when ev does not change the state.
func next(old State, ev Event) (State, bool) {
	switch ev.Name {
	case "SessionStart":
		// Compaction reports a start too, often in the middle of a turn: nothing changes.
		// A new session has no state yet: one that has was reached first by the prompt, whose
		// hook runs beside this one in Codex, and is not idle.
		late := ev.Source == "startup" && (old == Working || old == Waiting)
		if ev.Source != "compact" && !late {
			return Idle, true
		}
	case "UserPromptSubmit":
		return Working, true
	case "PostToolUse":
		// A tool ran, so a permission prompt was answered, or the turn goes on after a Stop
		// hook such as the gate blocked its end. A subagent may run tools in the background
		// after the turn ended. Otherwise the event only shows the session is alive.
		if old == Waiting || old == Idle && !ev.Subagent {
			return Working, true
		}
	case "Notification":
		switch ev.NotificationType {
		case "permission_prompt", "elicitation_dialog", "elicitation_url_dialog":
			return Waiting, true
		case "idle_prompt":
			return Idle, true
		}
	case "PermissionRequest": // Codex only: it is about to ask the user
		return Waiting, true
	case "Stop", "Interrupt": // Claude Code has Interrupt since 2.1.335
		return Idle, true
	case "StopFailure":
		if ev.Error == "rate_limit" {
			return Limited, true
		}
		return Failed, true
	case "SessionEnd":
		return Ended, true
	}
	return old, false
}

// Apply is s after ev at now, and whether the file needs writing. s is the zero Session when
// none is stored; base holds the fields the hook knows from its environment and input. An
// ended session changes only with SessionStart, so a late event of a background hook does
// not bring it back.
func Apply(s Session, stored bool, base Session, ev Event, now time.Time) (Session, bool) {
	now = now.UTC().Truncate(time.Second)
	state, changes := next(s.State, ev)
	if !stored {
		if !changes {
			state = Working // a session seen first in the middle of a turn
		}
		s = base
		s.Name = shortName(base.Name)
		s.State, s.Started, s.Since, s.Updated = state, now, now, now
		return s, true
	}
	if s.State == Ended && ev.Name != "SessionStart" {
		return s, false
	}
	if base.Cwd != "" {
		s.Cwd = base.Cwd
	}
	if base.Transcript != "" {
		s.Transcript = base.Transcript
	}
	renamed := false
	if ev.Name == "SessionStart" || ev.Name == "UserPromptSubmit" { // the events that carry the name
		name := shortName(base.Name)
		renamed = s.Name != name || s.Address != base.Address
		s.Name, s.Address = name, base.Address
	}
	if ev.Name == "UserPromptSubmit" && s.Gate != (Gate{}) { // a new prompt, and new work to check
		s.Gate, renamed = Gate{}, true
	}
	if changes && state != s.State {
		if s.State == Ended {
			s.Started = now // resumed with the same id
		}
		s.State, s.Since, s.Updated = state, now, now
		return s, true
	}
	if renamed || now.Sub(s.Updated) >= touchAfter {
		s.Updated = now
		return s, true
	}
	return s, false
}

func shortName(name string) string {
	if r := []rune(name); len(r) > maxName {
		return string(r[:maxName])
	}
	return name
}

// LastSign is the last time the session showed it was alive: its last write, or a later
// change to its transcript. mtime returns a file's modification time, false when it cannot.
func (s Session) LastSign(mtime func(string) (time.Time, bool)) time.Time {
	last := s.Updated
	if s.Transcript != "" {
		if t, ok := mtime(s.Transcript); ok && t.After(last) {
			last = t
		}
	}
	return last
}

// Stale reports whether a session that has not ended has shown no sign of life for
// StaleAfter at now.
func (s Session) Stale(now time.Time, mtime func(string) (time.Time, bool)) bool {
	return s.State != Ended && now.Sub(s.LastSign(mtime)) >= StaleAfter
}
