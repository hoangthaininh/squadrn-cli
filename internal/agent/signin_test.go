package agent

import (
	"testing"
	"time"

	"github.com/hoangthaininh/squadrn-cli/internal/profile"
)

func TestSignInLabel(t *testing.T) {
	in := func(m profile.Auth, source string) AuthStatus {
		return AuthStatus{LoggedIn: true, Method: m, Source: source}
	}
	for _, tt := range []struct {
		agent       profile.Agent
		st          AuthStatus
		label, name string
	}{
		{profile.AgentClaude, AuthStatus{}, "signed out", "another method"},
		{profile.AgentClaude, in(profile.AuthSubscription, "claude.ai"), "claude.ai subscription", "a claude.ai subscription"},
		{profile.AgentClaude, in(profile.AuthSubscription, "oauth_token"), "OAuth token", "an OAuth token"},
		{profile.AgentClaude, in(profile.AuthWIF, "oauth_token"), "Workload Identity Federation", "Workload Identity Federation"},
		{profile.AgentClaude, in(profile.AuthOAuthToken, "oauth_token"), "OAuth token", "an OAuth token"},
		{profile.AgentClaude, AuthStatus{LoggedIn: true, Unchecked: true, Method: profile.AuthOAuthToken, Source: "oauth_token"}, "OAuth token, not checked", "an OAuth token"},
		{profile.AgentClaude, in(profile.AuthAPIKey, "api_key"), "API key", "an API key"},
		{profile.AgentClaude, in(profile.AuthAPIKey, "api_key_helper"), "API key (apiKeyHelper)", "an API key"},
		{profile.AgentClaude, in("", "third_party"), "cloud provider", "another method"},
		{profile.AgentClaude, in("", "something_new"), "another method", "another method"},
		{profile.AgentCodex, in(profile.AuthSubscription, "chatgpt"), "ChatGPT", "ChatGPT"},
		{profile.AgentCodex, in(profile.AuthAPIKey, "api_key"), "API key", "an API key"},
		{profile.AgentCodex, in("", ""), "another method", "another method"},
	} {
		if got := SignInLabel(tt.agent, tt.st); got != tt.label {
			t.Errorf("SignInLabel(%s, %+v) = %q, want %q", tt.agent, tt.st, got, tt.label)
		}
		if got := SignInName(tt.agent, tt.st); got != tt.name {
			t.Errorf("SignInName(%s, %+v) = %q, want %q", tt.agent, tt.st, got, tt.name)
		}
	}
}

func TestTokenProblem(t *testing.T) {
	a := profile.Account{Name: "acme-2", Agent: profile.AgentClaude, Auth: profile.AuthOAuthToken, SecretExpires: "2027-06-30"} //nolint:gosec // a day, not a credential
	day := func(s string) time.Time {
		d, err := time.ParseInLocation(time.DateTime, s, time.Local)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	for now, want := range map[string]string{
		"2027-05-30 12:00:00": "",
		"2027-06-01 12:00:00": "auth.token_expiring",
		"2027-06-30 23:59:59": "auth.token_expiring", // its last day
		"2027-07-01 00:00:00": "auth.token_ended",
	} {
		got := ""
		if e := TokenProblem(a, day(now)); e != nil {
			got = e.Code
		}
		if got != want {
			t.Errorf("at %s: %q, want %q", now, got, want)
		}
	}
	a.SecretExpires = ""
	if e := TokenProblem(a, time.Now()); e != nil {
		t.Errorf("no day noted: %v", e)
	}
}
