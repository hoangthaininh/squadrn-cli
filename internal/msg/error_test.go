package msg

import (
	"errors"
	"maps"
	"slices"
	"testing"
)

// The catalog in docs/spec/messages.md, "Danh mục mã lỗi": every code with its exit code, plus
// state.invalid (ADR 0010), state.no_home (ADR 0011), state.io_failed and state.file_changed
// (ADR 0012), and the codes of sqd doctor (ADR 0023).
var specCodes = map[string]int{
	"usage.invalid":               2,
	"usage.confirmation_required": 2,
	"dependency.missing":          4,
	"profile.unsigned":            1,
	"profile.not_found":           1,
	"profile.invalid":             1,
	"profile.dirty":               1,
	"profile.history_rewritten":   1,
	"workspace.not_found":         1,
	"workspace.agent_not_allowed": 5,
	"workspace.not_synced":        1,
	"config.invalid":              1,
	"account.exists":              1,
	"workspace.exists":            1, // ADR 0031
	"account.in_profile":          1,
	"account.adopted":             1,
	"account.cannot_adopt":        1,
	"account.adoption_stale":      3,
	"auth.mismatch":               3,
	"secret.unresolved":           1,
	"agent.not_installed":         127,
	"agent.version_untested":      1,
	"agent.version_unsupported":   1,
	"agent.version_unreadable":    1,
	"state.locked":                1,
	"state.invalid":               1,
	"state.no_home":               1,
	"state.io_failed":             1,
	"state.file_changed":          1,
	"state.journal_pending":       1,
	"state.symlink":               1,
	"state.core_missing":          1,
	"state.anchor_stale":          1,
	"internal.unexpected":         1,
	"auth.identity_mismatch":      3,
	"launch.wrong_workspace":      1,
	"launch.no_settings":          1,
	"launch.settings_identity":    2,
	"launch.settings_unreadable":  2,
	// sqd doctor (ADR 0023)
	"state.pending":             3,
	"shim.not_first":            3,
	"shim.login_shell":          3, // ADR 0091
	"shim.missing":              3, // ADR 0031
	"env.credential_override":   3,
	"auth.shared_profile":       3,
	"instructions.not_excluded": 3,
	"install.name_conflict":     3,
	"auth.refused":              3, // ADR 0086
	"auth.sign_in_refused":      3, // ADR 0086
	"auth.signed_out":           3,
	"auth.wrong_config_dir":     3,
	"auth.expiring":             3,
	"plugin.not_loaded":         3,
	"hook.binary_invalid":       3,
	"launch.wrapper_invalid":    3,
	"agent.version_too_old":     3,
	"auth.wif_incomplete":       3,
	"agent.timeout":             3,
	// sqd sync and sqd doctor (ADR 0029)
	"profile.not_approved": 3,
	// the approved snapshot (ADR 0037)
	"profile.no_snapshot": 1,
	"profile.uncommitted": 1,
	"profile.not_synced":  3,
	"profile.not_a_repo":  1,
	// sqd init and sqd profile pull (ADR 0030)
	"profile.no_remote":    1,
	"profile.other_remote": 1,
	"profile.no_upstream":  1,
	"profile.diverged":     1,
	"profile.no_toml":      1,
	// ADR 0038
	"agent.exec_failed":         1,
	"workspace.dir_missing":     3,
	"workspace.gate_missing":    3,
	"workspace.gate_no_sandbox": 3, // ADR 0090
	// ADR 0039
	"workspace.selection_stale":  3,
	"session.no_transcript":      1,
	"session.resume_unsupported": 1,
	// ADR 0083
	"session.name_open": 1,
	// ADR 0045
	"auth.plan_mismatch": 3,
	// ADR 0078
	"auth.stored_login":    3,
	"auth.token_missing":   1,
	"auth.token_malformed": 1,
	"auth.token_expiring":  3,
	"auth.token_ended":     3,
	"profile.not_editable": 1,
	// ADR 0065
	"profile.not_removable":   1,
	"account.in_use":          1,
	"account.removal_pending": 1,
	// ADR 0064
	"account.not_synced": 1,
	// ADR 0063
	"workspace.no_spare_account": 1,
	// ADR 0060
	"workspace.advisor_deprecated": 3,
	// The Linux sandbox's packages, with the install command of the machine
	"dependency.sandbox_missing": 4,
	"dependency.sandbox_blocked": 4, // ADR 0074
}

func TestCatalog_CodesMatchSpec(t *testing.T) {
	got := slices.Sorted(maps.Keys(codes))
	want := slices.Sorted(maps.Keys(specCodes))
	if !slices.Equal(got, want) {
		t.Fatalf("catalog codes = %v\nwant %v", got, want)
	}
	for c, exit := range specCodes {
		if ExitCode(c) != exit {
			t.Errorf("ExitCode(%q) = %d, want %d", c, ExitCode(c), exit)
		}
	}
}

func TestCatalog_EveryCodeHasThreeParts(t *testing.T) {
	for c, e := range codes {
		if e.what.other == "" || e.why == "" || e.run+e.note == "" {
			t.Errorf("%s: what, why and run must all be set", c)
		}
	}
}

func TestExitCode_UnknownCodeIsRuntimeError(t *testing.T) {
	if got := ExitCode("no.such_code"); got != 1 {
		t.Fatalf("ExitCode(unknown) = %d, want 1", got)
	}
}

func TestRender_FillsPlaceholders(t *testing.T) {
	e := New("auth.mismatch", map[string]string{"account": "acme-claude", "actual": "an API key", "expected": "subscription"})

	what, why, run := Render(e)

	if what != "acme-claude is signed in with an API key, profile says subscription" {
		t.Errorf("what = %q", what)
	}
	if why != "The two methods bill and handle data differently." {
		t.Errorf("why = %q", why)
	}
	if run != "sqd account login acme-claude" {
		t.Errorf("run = %q", run)
	}
	if e.Error() != what {
		t.Errorf("Error() = %q, want the first line %q", e.Error(), what)
	}
}

func TestRender_EmptyCommandCollapsesSpace(t *testing.T) {
	_, _, run := Render(New("usage.invalid", map[string]string{"detail": "unknown flag: --nope", "command": ""}))

	if run != "sqd --help" {
		t.Fatalf("run = %q, want %q", run, "sqd --help")
	}
}

func TestRender_SuggestionReplacesWhy(t *testing.T) {
	e := New("usage.invalid", map[string]string{"detail": `unknown command "wokspace"`, "command": "", "suggestion": "workspace"})

	what, why, run := Render(e)

	if what != `unknown command "wokspace"` || why != `Did you mean "workspace"?` || run != "sqd --help" {
		t.Fatalf("Render() = %q, %q, %q", what, why, run)
	}
}

func TestRender_PluralFollowsCount(t *testing.T) {
	one, _, _ := Render(New("profile.invalid", map[string]string{"count": "1"}))
	many, _, _ := Render(New("profile.invalid", map[string]string{"count": "3"}))

	if one != "profile has 1 problem" || many != "profile has 3 problems" {
		t.Fatalf("Render() = %q and %q", one, many)
	}
}

func TestRender_UnknownCodeBecomesInternalError(t *testing.T) {
	what, why, _ := Render(&Error{Code: "no.such_code"})

	if what != "unexpected error: no.such_code" || why != "This is a bug in squadrn; attach the output of this command to a GitHub issue." {
		t.Fatalf("Render(unknown) = %q, %q", what, why)
	}
}

func TestError_WorksWithErrorsAs(t *testing.T) {
	var err error = New("state.locked", nil)
	var target *Error
	if !errors.As(err, &target) || target.Code != "state.locked" {
		t.Fatalf("errors.As did not find the *Error")
	}
}

func TestRender_ExplanationHasNoCommand(t *testing.T) {
	_, _, run := Render(New("state.locked", nil))
	command, note := RunParts(New("state.locked", nil))

	if command != "" || note != run || note != "Wait for it to finish, then run the command again." {
		t.Fatalf("RunParts() = %q, %q; Render run = %q", command, note, run)
	}
}

func TestRunParts_BareCommand(t *testing.T) {
	e := New("agent.version_untested", map[string]string{"agent": "claude", "version": "9", "min": "1", "max": "2", "ceiling": "3"})

	command, note := RunParts(e)
	_, _, run := Render(e)

	if command != "sqd sync --force" || note != "" || run != command {
		t.Fatalf("RunParts() = %q, %q; run = %q", command, note, run)
	}
}

// A usage error can run the corrected command line instead of the help.
func TestRunParts_UsageFix(t *testing.T) {
	e := New("usage.invalid", map[string]string{"detail": "x", "command": "account show", "suggestion": "acme", "fix": "sqd account show acme\x1b"})

	command, note := RunParts(e)

	if command != `sqd account show acme\x1b` || note != "" {
		t.Fatalf("RunParts() = %q, %q", command, note)
	}
}

func TestRender_UsageWhyOverride(t *testing.T) {
	e := New("usage.invalid", map[string]string{"detail": "x", "command": "", "why": "Check the list of commands in the help."})

	if _, why, _ := Render(e); why != "Check the list of commands in the help." {
		t.Fatalf("why = %q", why)
	}
}

// A value can never add a line, move the cursor or recolor the terminal.
func TestRender_EscapesControlCharactersInValues(t *testing.T) {
	e := New("account.exists", map[string]string{"name": "x\"\nerror: fake\x1b]0;pwned\x07\u202e"})

	what, _, _ := Render(e)

	want := `account "x"\nerror: fake\x1b]0;pwned\x07\u202e" already exists`
	if what != want {
		t.Fatalf("what = %q, want %q", what, want)
	}
}

func TestEscape(t *testing.T) {
	tests := []struct{ in, want string }{
		{"plain ~/code/Café", "plain ~/code/Café"},
		{"a\tb\rc\nd", `a\tb\rc\nd`},
		{"\x00\x1b[2J\x7f", `\x00\x1b[2J\x7f`},
		{"\u009b31m", `\u009b31m`},
		{"\u2066rtl\u2069", `\u2066rtl\u2069`},
		{"a\u200eb\u200fc\u061cd", `a\u200eb\u200fc\u061cd`},
		{"line\u2028para\u2029", `line\u2028para\u2029`},
		{"zero\u200dwidth joiner stays", "zero\u200dwidth joiner stays"},
		{"bad\xffutf8", `bad\xffutf8`},
	}
	for _, tt := range tests {
		if got := Escape(tt.in); got != tt.want {
			t.Errorf("Escape(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func FuzzEscape(f *testing.F) {
	f.Add("x\x1b[31m\n")
	f.Fuzz(func(t *testing.T, s string) {
		out := Escape(s)
		if needsEscape(out) {
			t.Fatalf("Escape(%q) = %q still holds unsafe characters", s, out)
		}
		if Escape(out) != out {
			t.Fatalf("Escape is not idempotent on %q", s)
		}
	})
}
