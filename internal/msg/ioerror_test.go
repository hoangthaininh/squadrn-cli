package msg

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"syscall"
	"testing"
)

func TestIOError_KeepsOnlyTheInnermostReason(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want string
	}{
		{"errno", fmt.Errorf("saving: %w", syscall.ENOSPC), "could not write /x: no space left on device"},
		{"path error", &fs.PathError{Op: "open", Path: "/other", Err: errors.New("odd")}, "could not write /x: odd"},
		{"link error", &os.LinkError{Op: "rename", Old: "/a", New: "/b", Err: errors.New("odd")}, "could not write /x: odd"},
		{"plain error", errors.New("odd failure"), "could not write /x: odd failure"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := IOError("write", "/x", tt.err)

			var e *Error
			if !errors.As(err, &e) || e.Code != "state.io_failed" || err.Error() != tt.want {
				t.Fatalf("IOError() = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestIOError_KeepsCodedErrorsAndNil(t *testing.T) {
	coded := fmt.Errorf("applying: %w", New("state.locked", nil))
	if got := IOError("write", "/x", coded); !errors.Is(got, coded) || IOError("write", "/x", nil) != nil {
		t.Fatal("IOError changed an error that already has a code, or wrapped nil")
	}
}

// A failure before anything was written, as in a dry run, says nothing changed instead of
// "recorded any changes it had already made" (ADR 0042).
func TestRender_IOFailureBeforeAnyWrite(t *testing.T) {
	e := New("state.io_failed", map[string]string{"action": "read", "path": "/x", "reason": "denied"})
	_, why, _ := Render(e)
	if !strings.Contains(why, "recorded any changes") {
		t.Fatalf("why = %q", why)
	}
	e.Args["unchanged"] = "true"
	if _, why, _ = Render(e); why != "squadrn stopped there; nothing was changed." {
		t.Fatalf("why = %q", why)
	}
}
