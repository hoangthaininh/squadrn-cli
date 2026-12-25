package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/compat"
)

func version(t *testing.T, s string) compat.Version {
	t.Helper()
	v, ok := compat.ParseVersion(s)
	if !ok {
		t.Fatalf("%q is not a version", s)
	}
	return v
}

func TestReport(t *testing.T) {
	const promote, release = "gh workflow run channel-stable.yml -f tag=v0.7.1", "make release"
	for _, tt := range []struct {
		name                         string
		stable, latest               string // Codex ceilings
		claude, codex, latestVersion string
		want, not                    []string
	}{
		{"room", "0.183.0", "0.185.0", "2.1.358", "0.180.0", "0.7.1", nil, nil},
		{"two minors away", "0.182.0", "0.185.0", "2.1.358", "0.180.4", "0.7.1", []string{"refuses Codex from 0.182.0 on", "0.180.4, is close to it", promote, `reason="stable stops at Codex 0.182.0"`}, []string{release, "Claude"}},
		{"at the ceiling", "0.182.0", "0.185.0", "2.1.358", "0.182.0", "0.7.1", []string{"0.182.0, is there already", promote}, nil},
		{"the newest release is short too", "0.182.0", "0.185.0", "2.1.358", "0.183.0", "0.7.1", []string{release}, []string{promote}},
		{"stable is the newest release", "0.182.0", "0.182.0", "2.1.358", "0.180.0", "0.3.1", []string{release}, []string{"channel-stable.yml"}},
		{"Claude Code at its next minor", "0.185.0", "0.185.0", "2.2.0", "0.180.0", "0.7.1", []string{"refuses Claude Code from 2.2.0 on", release}, []string{"Codex"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ceilings := func(codex string) map[string]compat.Version {
				return map[string]compat.Version{"claude": version(t, "2.2.0"), "codex": version(t, codex)}
			}
			got := report(built("0.3.1", ceilings(tt.stable)), built(tt.latestVersion, ceilings(tt.latest)),
				map[string]compat.Version{"claude": version(t, tt.claude), "codex": version(t, tt.codex)})
			if (got == "") != (len(tt.want) == 0) {
				t.Fatalf("report =\n%s", got)
			}
			for _, s := range tt.want {
				if !strings.Contains(got, s) {
					t.Errorf("want %q in\n%s", s, got)
				}
			}
			for _, s := range tt.not {
				if strings.Contains(got, s) {
					t.Errorf("%q should not be in\n%s", s, got)
				}
			}
		})
	}
}

func built(v string, c map[string]compat.Version) release { return release{version: v, ceilings: c} }

func TestLoad(t *testing.T) {
	if r, err := load("0.7.1", "../../internal/compat/agents.toml"); err != nil || len(r.ceilings) != 2 {
		t.Errorf("load = %+v, %v", r, err)
	}
	empty := filepath.Join(t.TempDir(), "agents.toml")
	if err := os.WriteFile(empty, []byte("[claude]\nceiling = \"2.2.0\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := load("0.7.1", empty); err == nil || !strings.Contains(err.Error(), "no ceiling for codex") {
		t.Errorf("load without a Codex ceiling = %v", err)
	}
	if _, err := load("", empty); err == nil {
		t.Error("load without a version should fail")
	}
}
