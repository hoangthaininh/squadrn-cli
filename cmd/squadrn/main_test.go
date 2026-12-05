package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rogpeppe/go-internal/testscript"
)

const cliPackage = "github.com/hoangthaininh/squadrn-cli/internal/cli"

func TestMain(m *testing.M) {
	testscript.Main(m, map[string]func(){
		"sqd":     func() { isolateCoverage(); os.Exit(run()) },
		"squadrn": func() { isolateCoverage(); os.Exit(run()) },
	})
}

func TestScript(t *testing.T) {
	if dir := os.Getenv("GOCOVERDIR"); dir != "" {
		// Runs after the parallel scripts, so every child has exited.
		t.Cleanup(func() { gatherCoverage(t, dir) })
	}
	testscript.Run(t, testscript.Params{
		Dir: filepath.Join("..", "..", "testdata", "script"),
	})
}

// Under -cover each child of this test binary writes its coverage at exit, the meta-data
// first under a temporary name built from the clock alone; on macOS, whose clock counts
// microseconds, two children exiting together pick the same name and one of them fails. A
// directory per child avoids the clash; gatherCoverage moves the results back.
func isolateCoverage() {
	dir := os.Getenv("GOCOVERDIR")
	if dir == "" {
		return
	}
	own := filepath.Join(dir, childCoverPrefix+strconv.Itoa(os.Getpid()))
	if err := os.Mkdir(own, 0o700); err == nil {
		_ = os.Setenv("GOCOVERDIR", own)
	}
}

const childCoverPrefix = "child-"

// gatherCoverage moves the counters of every child into dir. The meta-data of a child is the
// same file the test binary itself writes there at exit, so it is dropped.
func gatherCoverage(t *testing.T, dir string) {
	children, err := filepath.Glob(filepath.Join(dir, childCoverPrefix+"*"))
	if err != nil {
		t.Fatal(err)
	}
	for _, child := range children {
		counters, err := filepath.Glob(filepath.Join(child, "covcounters.*"))
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range counters {
			if err := os.Rename(c, filepath.Join(dir, filepath.Base(c))); err != nil {
				t.Errorf("gather coverage: %v", err)
			}
		}
		if err := os.RemoveAll(child); err != nil {
			t.Errorf("gather coverage: %v", err)
		}
	}
}

func TestVersion_PrintsLdflagsValues(t *testing.T) {
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go toolchain not in PATH")
	}
	bin := filepath.Join(t.TempDir(), "squadrn")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	ldflags := strings.Join([]string{
		"-X " + cliPackage + ".version=1.2.3",
		"-X " + cliPackage + ".commit=abc1234",
		"-X " + cliPackage + ".builtAt=2026-12-04T10:00:00Z",
	}, " ")
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()

	build := exec.CommandContext(ctx, goBin, "build", "-ldflags", ldflags, "-o", bin, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	out, err := exec.CommandContext(ctx, bin, "version").Output()
	if err != nil {
		t.Fatalf("squadrn version: %v", err)
	}

	want := "squadrn 1.2.3 (abc1234, built 2026-12-04T10:00:00Z)\n"
	if string(out) != want {
		t.Fatalf("squadrn version = %q, want %q", out, want)
	}
}
