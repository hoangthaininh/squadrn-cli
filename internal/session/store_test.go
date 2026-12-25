package session

import (
	"sync"
	"testing"
	"time"
)

// Hooks of one session run side by side in Codex: whatever the order they finish in, an ended
// session stays ended and a prompt is not taken for idle.
func TestUpdate_SideBySide(t *testing.T) {
	const id = "0b1e4d1a-0000-4000-8000-000000000001"
	for _, tt := range []struct {
		events []Event
		want   State
	}{
		{[]Event{{Name: "Stop"}, {Name: "SessionEnd"}}, Ended},
		{[]Event{{Name: "SessionStart", Source: "startup"}, {Name: "UserPromptSubmit"}}, Working},
	} {
		for range 40 {
			store := NewStore(t.TempDir())
			var wg sync.WaitGroup
			for _, ev := range tt.events {
				wg.Go(func() {
					err := store.Update(id, func(old Session, stored bool) (Session, bool) {
						return Apply(old, stored, Session{ID: id}, ev, time.Now())
					})
					if err != nil {
						t.Error(err)
					}
				})
			}
			wg.Wait()
			if got, _, err := store.Load(id); err != nil || got.State != tt.want {
				t.Fatalf("%v: state %q, %v; want %q", tt.events, got.State, err, tt.want)
			}
		}
	}
}
