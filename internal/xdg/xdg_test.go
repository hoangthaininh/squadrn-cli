package xdg

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestDirsFor_ResolvesSources(t *testing.T) {
	home := "/home/you"
	tests := []struct {
		name string
		env  map[string]string
		want Dirs
	}{
		{
			name: "defaults under home",
			want: Dirs{
				Config: "/home/you/.config/squadrn",
				Data:   "/home/you/.local/share/squadrn",
				State:  "/home/you/.local/state/squadrn",
			},
		},
		{
			name: "XDG variables win over defaults",
			env:  map[string]string{"XDG_CONFIG_HOME": "/x/config", "XDG_DATA_HOME": "/x/data", "XDG_STATE_HOME": "/x/state"},
			want: Dirs{Config: "/x/config/squadrn", Data: "/x/data/squadrn", State: "/x/state/squadrn"},
		},
		{
			name: "relative XDG values are ignored as the XDG spec requires",
			env:  map[string]string{"XDG_CONFIG_HOME": "rel/config"},
			want: Dirs{
				Config: "/home/you/.config/squadrn",
				Data:   "/home/you/.local/share/squadrn",
				State:  "/home/you/.local/state/squadrn",
			},
		},
		{
			name: "SQUADRN_HOME gathers all three under one root",
			env:  map[string]string{"SQUADRN_HOME": "/opt/sq/", "XDG_CONFIG_HOME": "/x/config"},
			want: Dirs{Config: "/opt/sq/config", Data: "/opt/sq/data", State: "/opt/sq/state"},
		},
		{
			name: "relative SQUADRN_HOME is ignored",
			env:  map[string]string{"SQUADRN_HOME": "sq"},
			want: Dirs{
				Config: "/home/you/.config/squadrn",
				Data:   "/home/you/.local/share/squadrn",
				State:  "/home/you/.local/state/squadrn",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := DirsFor(home, env(tt.env)); got != tt.want {
				t.Fatalf("DirsFor() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestExpand_ReplacesLeadingTildeOnly(t *testing.T) {
	tests := []struct{ in, want string }{
		{"~", "/home/you"},
		{"~/code/acme", "/home/you/code/acme"},
		{"~other/x", "~other/x"},
		{"/abs/~/x", "/abs/~/x"},
		{"rel", "rel"},
	}
	for _, tt := range tests {
		if got := Expand(tt.in, "/home/you"); got != tt.want {
			t.Errorf("Expand(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestAbbreviate_ShowsHomeAsTilde(t *testing.T) {
	tests := []struct{ in, want string }{
		{"/home/you", "~"},
		{"/home/you/.local/share/squadrn", "~/.local/share/squadrn"},
		{"/home/young/x", "/home/young/x"},
		{"/etc/hosts", "/etc/hosts"},
	}
	for _, tt := range tests {
		if got := Abbreviate(tt.in, "/home/you"); got != tt.want {
			t.Errorf("Abbreviate(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
	if got := Abbreviate("/x", ""); got != "/x" {
		t.Errorf("Abbreviate with empty home = %q, want /x", got)
	}
}

func TestDirsFor_UsesFilepathJoin(t *testing.T) {
	d := DirsFor("/h", env(nil))
	if d.Config != filepath.Join("/h", ".config", "squadrn") {
		t.Fatalf("Config = %q", d.Config)
	}
}

func TestHome_RequiresAnAbsolutePath(t *testing.T) {
	for _, bad := range []string{"", "rel/home", "."} {
		_, err := Home(env(map[string]string{"HOME": bad}))
		var e *msg.Error
		if !errors.As(err, &e) || e.Code != "state.no_home" {
			t.Errorf("Home(%q) error = %v, want state.no_home", bad, err)
		}
	}
	if got, err := Home(env(map[string]string{"HOME": "/home/you/"})); err != nil || got != "/home/you" {
		t.Fatalf("Home() = %q, %v", got, err)
	}
}

func TestExpandAndAbbreviate_IgnoreAnUnusableHome(t *testing.T) {
	if got := Expand("~/x", ""); got != "~/x" {
		t.Errorf("Expand with empty home = %q, want it unchanged", got)
	}
	if got := Abbreviate("/etc/hosts", "/"); got != "/etc/hosts" {
		t.Errorf("Abbreviate with home / = %q", got)
	}
	if got := Abbreviate("rel/x", "rel"); got != "rel/x" {
		t.Errorf("Abbreviate with relative home = %q", got)
	}
}
