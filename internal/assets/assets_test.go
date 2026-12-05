package assets

import (
	"encoding/json"
	"io/fs"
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

func TestAssets_ExcludesEvals(t *testing.T) {
	if _, err := fs.Stat(Plugins(), "squadrn-core/evals"); err == nil {
		t.Fatal("evals/ is embedded; it must stay out of the binary")
	}
}
