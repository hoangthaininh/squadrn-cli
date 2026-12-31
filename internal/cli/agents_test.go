package cli

import (
	"slices"
	"strings"
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/compat"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/workspace"
)

// What a new agent needs besides its name: words, an entry in agents.toml and an adapter.
func TestTextsOf_EveryAgent(t *testing.T) {
	adapters := workspace.Machine{Profile: &profile.Profile{}}.Adapters()
	for _, a := range profile.Agents() {
		if c, ok := compat.For(string(a)); !ok || !strings.HasPrefix(c.InstallURL, "https://") {
			t.Errorf("%s: no entry with an install_url in agents.toml", a)
		}
		if !slices.ContainsFunc(adapters, func(ad agent.Adapter) bool { return ad.Name() == string(a) }) {
			t.Errorf("%s: no adapter", a)
		}
		if w := textsOf(a); w.Product == "" || w.Short == "" || w.Column == "" || w.Row == "" || w.AddFlag == "" {
			t.Errorf("%s: a text is missing: %+v", a, w)
		}
	}
}
