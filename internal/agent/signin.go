package agent

import (
	"strings"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
)

// SignInProblem compares how a is signed in with the profile, as account login does after
// the official sign-in and doctor does each run: signed out, another method, or another
// identity than the account's. It returns nil when the sign-in matches.
func SignInProblem(a profile.Account, st AuthStatus) *msg.Error {
	switch {
	case !st.LoggedIn:
		return msg.New("auth.signed_out", map[string]string{"account": a.Name})
	case st.Method != a.Auth:
		return msg.New("auth.mismatch", map[string]string{
			"account": a.Name, "actual": MethodName(a.Agent, st.Method), "expected": string(a.Auth),
		})
	case a.Identity != "" && st.Email != "" && !strings.EqualFold(st.Email, a.Identity):
		return msg.New("auth.identity_mismatch", map[string]string{
			"account": a.Name, "actual": st.Email, "expected": a.Identity,
		})
	}
	return nil
}

// MethodName says how an account is signed in, in the words of each agent: "a claude.ai
// subscription", "ChatGPT", "an API key"; "another method" for one squadrn does not map.
func MethodName(a profile.Agent, m profile.Auth) string {
	switch m {
	case profile.AuthAPIKey:
		return msg.Text("doctor.method.api_key", nil)
	case profile.AuthWIF:
		return msg.Text("doctor.method.wif", nil)
	case profile.AuthSubscription:
		if a == profile.AgentCodex {
			return msg.Text("doctor.method.chatgpt", nil)
		}
		return msg.Text("doctor.method.claude", nil)
	}
	return msg.Text("doctor.method.other", nil)
}
