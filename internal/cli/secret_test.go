package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/secret"
)

func TestSecretResolve_RefusesAnythingButAPipe(t *testing.T) {
	oldResolve := resolve
	t.Cleanup(func() { resolve = oldResolve })
	resolve = func(context.Context, secret.Ref) (secret.Value, error) {
		t.Fatal("a backend ran although stdout is a terminal")
		return secret.Value{}, nil
	}
	dir := t.TempDir()
	open := func(name string) *os.File {
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = f.Close() })
		return f
	}
	stdout, stderr := open("stdout"), open("stderr")
	getenv := func(k string) string { return map[string]string{"HOME": dir}[k] }
	code := Execute([]string{"internal", "secret-resolve", "any"}, nil, stdout, stderr, getenv)
	out, _ := os.ReadFile(stdout.Name())
	errOut, _ := os.ReadFile(stderr.Name())
	// stdout is a regular file here, as for "> key.txt".
	if code != 2 || len(out) != 0 || !strings.Contains(string(errOut), "refusing to write a secret anywhere but a pipe") {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
}

func TestReason_NamesTheKindOfFailure(t *testing.T) {
	fail := func(ref secret.Ref, program string, why error) error {
		return &secret.Error{Ref: ref, Backend: ref.Backend(), Program: program, Reason: why}
	}
	tests := []struct {
		err  error
		want string
	}{
		{fail("pass:a", "pass", &secret.ExitError{Code: 2}), "pass exited with status 2"},
		{fail("pass:-x", "", secret.ErrInvalid), "not a valid reference"},
		{fail("op://v/i/f", "op", secret.ErrNotInstalled), "op is not installed"},
		{fail("op://v/i/f", "op", secret.ErrTimeout), "op gave no answer within 30 seconds"},
		{fail("keychain:s/a", "security", secret.ErrEmpty), "the value is empty"},
		{fail("env:CI_KEY", "", secret.ErrUnset), "CI_KEY is not set"},
		{fail("pass:a", "pass", secret.ErrTooLarge), "pass printed more than 1 MiB"},
		{fail("pass:a", "pass", context.Canceled), "interrupted"},
		{fail("pass:a", "pass", secret.ErrInterrupted), "interrupted"},
		{fail("pass:a", "pass", os.ErrPermission), "pass could not be started"},
		{os.ErrPermission, "the backend failed"},
	}
	for _, tt := range tests {
		if got := reason(tt.err); got != tt.want {
			t.Errorf("reason(%v) = %q, want %q", tt.err, got, tt.want)
		}
	}
}
