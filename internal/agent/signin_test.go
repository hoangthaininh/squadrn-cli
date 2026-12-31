package agent

import (
	"testing"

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
