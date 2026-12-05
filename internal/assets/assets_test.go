package assets

import (
	"encoding/json"
	"io/fs"
	"strings"
	"testing"
)

func TestAssets_IncludesPluginManifest(t *testing.T) {
	data, err := fs.ReadFile(Plugins(), "squadrn-core/.claude-plugin/plugin.json")
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct{ Name string }
	if err := json.Unmarshal(data, &manifest); err != nil || manifest.Name != "squadrn-core" {
		t.Fatalf("plugin.json = %s (%v)", data, err)
	}
}

func TestAssets_IncludesHooksTemplate(t *testing.T) {
	data, err := fs.ReadFile(Plugins(), "squadrn-core/hooks/hooks.json.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "{{.Binary}} internal hook guard-workspace") {
		t.Fatalf("hooks.json.tmpl does not run guard-workspace:\n%s", data)
	}
	if _, err := fs.Stat(Plugins(), "squadrn-core/hooks/hooks.json"); err == nil {
		t.Fatal("a rendered hooks.json is embedded; only the template belongs in the binary")
	}
}

func TestAssets_ExcludesEvals(t *testing.T) {
	if _, err := fs.Stat(Plugins(), "squadrn-core/evals"); err == nil {
		t.Fatal("evals/ is embedded; it must stay out of the binary")
	}
}
