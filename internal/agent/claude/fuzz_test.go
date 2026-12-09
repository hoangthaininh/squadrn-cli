package claude

import (
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/profile"
)

// The JSON of claude auth status and claude plugin list comes from another program whose
// shape may change: parsing it must never panic, whatever it holds.
func FuzzParseStatus(f *testing.F) {
	f.Add([]byte(`{"loggedIn": true, "authMethod": "claude.ai", "email": "a@b.c", "configDirectory": "/x", "loginExpiresAt": "2026-12-12T00:00:00Z"}`))
	f.Add([]byte(`{"loggedIn": true, "loginExpiresAt": 1765497600}`))
	f.Add([]byte(`{"loggedIn": false, "authMethod": "none"}`))
	f.Add([]byte(`null`))
	f.Fuzz(func(t *testing.T, out []byte) {
		st, err := parseStatus(out, profile.AuthSubscription)
		if err == nil && !st.LoggedIn && (st.Method != "" || st.Email != "") {
			t.Errorf("signed out with a method or email: %+v", st)
		}
	})
}

func FuzzListsPlugin(f *testing.F) {
	f.Add([]byte(`[{"id": "squadrn-core@inline", "enabled": true}]`))
	f.Add([]byte(`{"plugins": {"squadrn-core@inline": {"enabled": false}}}`))
	f.Add([]byte(`["squadrn-core@inline"]`))
	f.Add([]byte(`[[[[[["squadrn-core@inline"]]]]]]`))
	f.Fuzz(func(_ *testing.T, out []byte) {
		ListsPlugin(out, CorePlugin)
	})
}
