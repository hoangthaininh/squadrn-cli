package cli

import (
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/profile"
)

func TestTextsOf_EveryAgent(t *testing.T) {
	for _, a := range profile.Agents() {
		if w := textsOf(a); w.Product == "" || w.Column == "" || w.Row == "" || w.AddFlag == "" {
			t.Errorf("%s: a text is missing: %+v", a, w)
		}
	}
}
