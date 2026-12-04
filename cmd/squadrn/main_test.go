package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/rogpeppe/go-internal/testscript"
)

const cliPackage = "github.com/hoangthaininh/squadrn-cli/internal/cli"

func TestMain(m *testing.M) {
	testscript.Main(m, map[string]func(){
		"sqd":     func() { os.Exit(run()) },
		"squadrn": func() { os.Exit(run()) },
	})
}

func TestScript(t *testing.T) {
	testscript.Run(t, testscript.Params{
		Dir: filepath.Join("..", "..", "testdata", "script"),
	})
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
