package shim

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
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
