package agent

import (
	"slices"
	"strings"
	"time"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/secret"
)

// SignInProblem compares how a is signed in with the profile, as account login does after
// the official sign-in and doctor does each run: signed out, another method, or another
// identity than the account's. It returns nil when the sign-in matches, or cannot be told from here.
func SignInProblem(a profile.Account, st AuthStatus) *msg.Error {
	switch {
	case st.Hidden:
		return nil
	case !st.LoggedIn:
		return msg.New("auth.signed_out", map[string]string{"account": a.Name})
	case st.Method != a.Auth:
		return msg.New("auth.mismatch", map[string]string{
			"account": a.Name, "actual": SignInName(a.Agent, st), "expected": string(a.Auth),
		})
	case a.Identity != "" && st.Email != "" && !strings.EqualFold(st.Email, a.Identity):
		return msg.New("auth.identity_mismatch", map[string]string{
			"account": a.Name, "actual": st.Email, "expected": a.Identity,
		})
	}
	return nil
}

// SignInName says how an account is signed in, as MethodName does, from what the agent reported:
// an OAuth token is not called a claude.ai subscription, though the profile's auth covers both.
func SignInName(a profile.Agent, st AuthStatus) string {
	if st.Source == "oauth_token" && st.Method != profile.AuthWIF {
		return msg.Text("doctor.method.oauth_token", nil)
	}
	return MethodName(a, st.Method)
}

// SignInLabel is SignInName as a table cell, which also tells an API key from one that
// apiKeyHelper hands over, and names a cloud provider.
func SignInLabel(a profile.Agent, st AuthStatus) string {
	switch {
	case st.Hidden:
		return msg.Text("account.method.hidden", nil)
	case !st.LoggedIn:
		return msg.Text("account.method.signed_out", nil)
	case st.Method == profile.AuthWIF:
		return msg.Text("doctor.method.wif", nil)
	case st.Unchecked:
		return msg.Text("account.method.oauth_unchecked", nil)
	case st.Source == "oauth_token":
		return msg.Text("account.method.oauth_token", nil)
	case st.Source == "api_key_helper":
		return msg.Text("account.method.api_key_helper", nil)
	case st.Source == "third_party":
		return msg.Text("account.method.third_party", nil)
	case st.Method == profile.AuthAPIKey:
		return msg.Text("account.method.api_key", nil)
	case st.Method == profile.AuthSubscription && a == profile.AgentCodex:
		return msg.Text("doctor.method.chatgpt", nil)
	case st.Method == profile.AuthSubscription && a == profile.AgentClaude:
		return msg.Text("account.method.claude", nil)
	}
	return msg.Text("account.method.other", nil)
}

// MethodName says how an account is signed in, in the words of each agent: "a claude.ai
// subscription", "ChatGPT", "an API key"; "another method" for one squadrn does not map.
func MethodName(a profile.Agent, m profile.Auth) string {
	switch m {
	case profile.AuthAPIKey:
		return msg.Text("doctor.method.api_key", nil)
	case profile.AuthOAuthToken:
		return msg.Text("doctor.method.oauth_token", nil)
	case profile.AuthWIF:
		return msg.Text("doctor.method.wif", nil)
	case profile.AuthSubscription:
		switch a {
		case profile.AgentClaude:
			return msg.Text("doctor.method.claude", nil)
		case profile.AgentCodex:
			return msg.Text("doctor.method.chatgpt", nil)
		}
	}
	return msg.Text("doctor.method.other", nil)
}

// tokenExpiringWithin is how long before its last day a token is worth a warning.
const tokenExpiringWithin = 30 * 24 * time.Hour

// TokenProblem is what the day its owner noted says about the token of an oauth-token account
// at now: that it ended, that it ends soon, or nil. Nothing else tells when a token ends
// (ADR 0078).
func TokenProblem(a profile.Account, now time.Time) *msg.Error {
	end := a.TokenEnd()
	if a.Auth != profile.AuthOAuthToken || end.IsZero() {
		return nil
	}
	switch {
	case !now.Before(end.AddDate(0, 0, 1)):
		return msg.New("auth.token_ended", map[string]string{"account": a.Name, "date": a.SecretExpires})
	case end.Sub(now) < tokenExpiringWithin:
		return msg.New("auth.token_expiring", map[string]string{"account": a.Name, "date": a.SecretExpires})
	}
	return nil
}

// TokenMissing is the error for an account whose token is not where the profile says.
func TokenMissing(account string, ref secret.Ref) *msg.Error {
	return msg.New("auth.token_missing", map[string]string{"account": account, "ref": string(ref), "command": "sqd account token " + account})
}

// minTokenLen is well below the length of a token of claude setup-token, about 108 characters on
// 2.1.352, and above that of most passwords. The docs give no format, so nothing else about a
// token is assumed.
const minTokenLen = 40

// TokenShape is the error for a value at ref that cannot be a token of claude setup-token: too
// short, or with a character that is not visible ASCII. command is what puts a token in its
// place. The error says nothing of the value, which may be a password typed by mistake.
func TokenShape(v secret.Value, ref secret.Ref, command string) error {
	b := v.Reveal()
	if len(b) >= minTokenLen && !slices.ContainsFunc(b, func(c byte) bool { return c <= ' ' || c > '~' }) {
		return nil
	}
	return msg.New("auth.token_malformed", map[string]string{"ref": string(ref), "command": command})
}
