package secret

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestPresent_LooksWithoutReadingTheValue(t *testing.T) {
	home := t.TempDir()
	store := filepath.Join(home, ".password-store", "openai")
	if err := os.MkdirAll(store, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(store, "acme-ci.gpg"), []byte("encrypted"), 0o600); err != nil {
		t.Fatal(err)
	}
	// A fake security that finds only squadrn/acme and fails if asked for the password.
	bin := t.TempDir()
	fake := "#!/bin/sh\nfor a; do [ \"$a\" = -w ] && exit 99; done\n[ \"$3\" = squadrn ] && [ \"$5\" = acme ] && { echo 'keychain: attributes'; exit 0; }\nexit 44\n"
	if err := os.WriteFile(filepath.Join(bin, "security"), []byte(fake), 0o700); err != nil { //nolint:gosec // a test program
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	env := map[string]string{"SET_KEY": "sk-value"}
	getenv := func(k string) string { return env[k] }
	cases := []struct {
		ref     Ref
		present bool
		err     error
	}{
		{"pass:openai/acme-ci", true, nil},
		{"pass:openai/other", false, nil},
		{"keychain:squadrn/acme", true, nil},
		{"keychain:squadrn/globex", false, nil},
		{"env:SET_KEY", true, nil},
		{"env:UNSET_KEY", false, nil},
		{"op://Dev/OpenAI/credential", false, ErrNotChecked},
		{"pass:../escape", false, ErrInvalid},
	}
	for _, tc := range cases {
		got, err := Present(context.Background(), tc.ref, getenv, home)
		if got != tc.present || !errors.Is(err, tc.err) {
			t.Errorf("Present(%s) = %v, %v; want %v, %v", tc.ref, got, err, tc.present, tc.err)
		}
	}
	// PASSWORD_STORE_DIR moves the store.
	env["PASSWORD_STORE_DIR"] = filepath.Join(home, "elsewhere")
	if got, _ := Present(context.Background(), "pass:openai/acme-ci", getenv, home); got {
		t.Error("PASSWORD_STORE_DIR was ignored")
	}
	t.Setenv("PATH", t.TempDir())
	if _, err := Present(context.Background(), "keychain:squadrn/acme", getenv, home); !errors.Is(err, ErrNotInstalled) {
		t.Errorf("without security: %v", err)
	}
}
