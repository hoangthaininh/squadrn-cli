package usage

import (
	"sync"
	"testing"
	"time"
)

// The status line of one session must not write over the limit another one just hit.
func TestRecord_KeepsALimitHitMeanwhile(t *testing.T) {
	now := time.Now()
	for i := range 40 {
		store := NewStore(t.TempDir())
		five := &Window{UsedPercent: 100, ResetsAt: now.Add(time.Hour)}
		if _, err := store.Record(Reading{Account: "work", ObservedAt: now.Add(-time.Hour), FiveHour: five}); err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		wg.Go(func() { _, _, _ = store.MarkLimited("work", now) })
		wg.Go(func() { _, _ = store.Record(Reading{Account: "work", ObservedAt: now, FiveHour: five}) })
		wg.Wait()
		if r, _, err := store.Load("work"); err != nil || r.LimitedSince.IsZero() {
			t.Fatalf("round %d: the limit is lost: %+v, %v", i, r, err)
		}
	}
}
