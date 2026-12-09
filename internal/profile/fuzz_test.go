package profile

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
)

// FuzzProfileLoad: any document either loads or fails with a non-empty ValidationError
// whose paths and messages are safe to print and never use the decoder's Go wording.
func FuzzProfileLoad(f *testing.F) {
	sample, err := os.ReadFile(filepath.Join("testdata", "sample.toml"))
	if err != nil {
		f.Fatal(err)
	}
	f.Add(string(sample))
	f.Add(base)
	f.Add(base + proProfile + "\n[workspace.me.agent]\nmodel = \"opusplan\"\n")
	f.Add("schema = 1\n[workspace.\"\\u001b[2J\"]\ndir = \"~/x\"\n")
	f.Add("schema = 1\n[[account]]\nagent = 1\n")
	f.Add("schema = 1\naccount = { a = { agent = \"claude\", plan = [1] } }\n")
	f.Add("[account.x\n")
	home := f.TempDir()
	f.Fuzz(func(t *testing.T, doc string) {
		p, err := parse([]byte(doc), home, nil)
		if err == nil {
			if p == nil {
				t.Fatal("no error and no profile")
			}
			return
		}
		var ve *ValidationError
		if !errors.As(err, &ve) || len(ve.Problems) == 0 {
			t.Fatalf("error %v is not a non-empty ValidationError", err)
		}
		for _, pr := range ve.Problems {
			for _, s := range []string{pr.Path, pr.Message} {
				if msg.Escape(s) != s {
					t.Fatalf("problem %q has characters unsafe to print", s)
				}
			}
			if pr.Message == "" || strings.Contains(pr.Message, "Go value") || strings.Contains(pr.Message, "reflect.") {
				t.Fatalf("problem %+v has an empty message or the decoder's wording", pr)
			}
		}
	})
}
