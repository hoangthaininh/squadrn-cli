package shim

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hoangthaininh/squadrn-cli/internal/usage"
)

// benchFixture is the sample machine with a PATH of a dozen folders, the real agent last.
func benchFixture(tb testing.TB) *fixture {
	f := newFixture(tb)
	var path []string
	for i := range 10 {
		path = append(path, fmt.Sprintf("/nonexistent/%d/bin", i))
	}
	f.env["PATH"] = strings.Join(append([]string{f.env["PATH"]}, path...), ":")
	return f
}

// BenchmarkShimResolve measures the shim from start to the moment before exec: HOME and
// config, the profile, the workspace, the real binary, the environment and the arguments.
func BenchmarkShimResolve(b *testing.B) {
	f := benchFixture(b)
	pr, _ := f.process("claude", "work/acme/api", "-p", "hi")
	pr.StdoutTTY = false
	b.ReportAllocs()
	for b.Loop() {
		if _, err := Resolve(pr.Request); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkShimResolveLeastUsed is BenchmarkShimResolve for a workspace with pick =
// "least-used" and a reading for each account of its pool (ADR 0046).
func BenchmarkShimResolveLeastUsed(b *testing.B) {
	f := benchFixture(b)
	body := strings.Replace(sampleProfile, "claude = \"acme-claude\"\ncodex  = \"acme-codex\"\n",
		"claude = [\"acme-claude\", \"home-claude\"]\ncodex  = \"acme-codex\"\npick   = \"least-used\"\n", 1)
	if body == sampleProfile {
		b.Fatal("the sample profile changed; update the benchmark")
	}
	f.write(filepath.Join(f.dirs.Config, "profile", "squadrn.toml"), body, 0o600)
	f.write(f.snapshot(), body, 0o600)
	store := usage.NewStore(f.dirs.State)
	for i, name := range []string{"acme-claude", "home-claude"} {
		r := usage.Reading{Account: name, Agent: "claude", ObservedAt: time.Now(),
			FiveHour: &usage.Window{UsedPercent: float64(60 - 40*i), ResetsAt: time.Now().Add(time.Hour)}}
		if _, err := store.Record(r); err != nil {
			b.Fatal(err)
		}
	}
	pr, _ := f.process("claude", "work/acme/api", "-p", "hi")
	pr.StdoutTTY = false
	if pl, err := Resolve(pr.Request); err != nil || pl.Account != "home-claude" {
		b.Fatalf("Resolve = %q, %v; want the least used home-claude", pl.Account, err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := Resolve(pr.Request); err != nil {
			b.Fatal(err)
		}
	}
}

// The budget is a median under 10 ms and a p99 under 25 ms before exec (spec "Ngân sách
// hiệu năng"). Under -race everything runs several times slower, so the test only reports.
func TestShim_LatencyBudget(t *testing.T) {
	if testing.Short() {
		t.Skip("timing test")
	}
	f := benchFixture(t)
	pr, _ := f.process("claude", "work/acme/api")
	const runs = 500
	times := make([]time.Duration, runs)
	for i := range times {
		start := time.Now()
		if _, err := Resolve(pr.Request); err != nil {
			t.Fatal(err)
		}
		times[i] = time.Since(start)
	}
	slices.Sort(times)
	median, p99 := times[runs/2], times[runs*99/100]
	t.Logf("median %v, p99 %v over %d runs", median, p99, runs)
	if !raceEnabled && (median > 10*time.Millisecond || p99 > 25*time.Millisecond) {
		t.Errorf("median %v, p99 %v: over the budget of 10 ms and 25 ms", median, p99)
	}
}
