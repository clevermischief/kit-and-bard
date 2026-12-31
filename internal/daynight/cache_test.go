package daynight

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"
)

type clock struct{ now time.Time }

func (c *clock) Now() time.Time      { return c.now }
func (c *clock) add(d time.Duration) { c.now = c.now.Add(d) }
func ptr[T any](value T) *T          { return &value }
func schedule(day, night int) Schedule {
	return Schedule{DayMax: ptr(day), NightMax: ptr(night), DayStarts: ptr("07:00"), NightStarts: ptr("19:30")}
}

func fixture(t *testing.T, reads map[string]Schedule) (*Cache, *clock, *[]string, *int) {
	t.Helper()
	c := &clock{now: time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC)}
	var asked []string
	changes := 0
	cache, err := New(Options{Now: c.Now, Logger: slog.New(slog.DiscardHandler), Changed: func() { changes++ },
		Read: func(_ context.Context, id string) (Schedule, error) {
			asked = append(asked, id)
			s, ok := reads[id]
			if !ok {
				return Schedule{}, errors.New("unavailable")
			}
			return s, nil
		}})
	if err != nil {
		t.Fatal(err)
	}
	return cache, c, &asked, &changes
}

// drain runs one pass of the worker's loop body without the ticker.
func drain(cache *Cache) {
	for id := cache.next(); id != ""; id = cache.next() {
		cache.refresh(context.Background(), id)
	}
}

func TestReadsEachPlayerOnceThenEverySixHours(t *testing.T) {
	cache, c, asked, changes := fixture(t, map[string]Schedule{"a": schedule(16, 11), "b": schedule(12, 8)})
	cache.Observe([]Observation{{PlayerID: "b"}, {PlayerID: "a"}})
	if cache.Get("a") != nil {
		t.Fatal("a schedule before any read")
	}
	drain(cache)
	if len(*asked) != 2 || (*asked)[0] != "a" || *changes != 2 {
		t.Fatalf("asked %v, changes %d", *asked, *changes)
	}
	if s := cache.Get("b"); s == nil || *s.DayMax != 12 || *s.NightStarts != "19:30" {
		t.Fatalf("b = %+v", s)
	}
	c.add(RefreshEvery - time.Minute)
	drain(cache)
	if len(*asked) != 2 {
		t.Fatalf("read again too soon: %v", *asked)
	}
	c.add(time.Minute)
	drain(cache)
	if len(*asked) != 4 || *changes != 2 {
		t.Fatalf("six-hour refresh: asked %v, changes %d (same values must not republish)", *asked, *changes)
	}
}

func TestFailuresWaitBeforeRetrying(t *testing.T) {
	cache, c, asked, _ := fixture(t, map[string]Schedule{})
	cache.Observe([]Observation{{PlayerID: "a"}})
	drain(cache)
	c.add(RetryAfter - time.Second)
	drain(cache)
	if len(*asked) != 1 {
		t.Fatalf("retried too soon: %v", *asked)
	}
	c.add(time.Second)
	drain(cache)
	if len(*asked) != 2 {
		t.Fatalf("no retry: %v", *asked)
	}
}

func TestLimiterOnlyChangePublishesAndRemainsIndependent(t *testing.T) {
	s := schedule(16, 11)
	cache, _, _, changes := fixture(t, map[string]Schedule{"a": s})
	cache.Observe([]Observation{{PlayerID: "a"}})
	drain(cache)
	s.HeadphoneVolumeLimited = ptr(false)
	cache.Saved("a", s)
	*s.HeadphoneVolumeLimited = true
	if *changes != 2 || *cache.Get("a").HeadphoneVolumeLimited {
		t.Fatal("a limiter-only change must publish an independent copy")
	}
	cache.Saved("a", s)
	if *changes != 3 || !*cache.Get("a").HeadphoneVolumeLimited {
		t.Fatal("missed a change in the official app")
	}
}

func TestALiveLimitTheScheduleCannotExplainIsReadOnce(t *testing.T) {
	reads := map[string]Schedule{"a": schedule(16, 11)}
	cache, c, asked, changes := fixture(t, reads)
	cache.Observe([]Observation{{PlayerID: "a", DayMode: ptr(true), VolumeMax: ptr[int64](16)}})
	drain(cache)
	// The official app lowers the day limit to 10: the player now reports 10 in day mode.
	reads["a"] = schedule(10, 11)
	cache.Observe([]Observation{{PlayerID: "a", DayMode: ptr(true), VolumeMax: ptr[int64](10)}})
	c.add(MismatchHold - time.Second)
	cache.Observe([]Observation{{PlayerID: "a", DayMode: ptr(true), VolumeMax: ptr[int64](10)}})
	drain(cache)
	if len(*asked) != 1 {
		t.Fatalf("read before the hold passed: %v", *asked)
	}
	c.add(time.Second)
	drain(cache)
	if len(*asked) != 2 || *changes != 2 || *cache.Get("a").DayMax != 10 {
		t.Fatalf("asked %v, changes %d, schedule %+v", *asked, *changes, cache.Get("a"))
	}
}

func TestADisagreementTheConfigDoesNotExplainIsNotReadAgain(t *testing.T) {
	cache, c, asked, _ := fixture(t, map[string]Schedule{"a": schedule(16, 11)})
	cache.Observe([]Observation{{PlayerID: "a"}})
	drain(cache)
	// Headphones, say, hold the limit at 8 although the config says 16.
	for range 5 {
		cache.Observe([]Observation{{PlayerID: "a", DayMode: ptr(true), VolumeMax: ptr[int64](8)}})
		c.add(MismatchHold)
		drain(cache)
	}
	if len(*asked) != 2 {
		t.Fatalf("one confirming read expected: %v", *asked)
	}
	// Night comes and the limit matches; a later disagreement is new and is read again.
	cache.Observe([]Observation{{PlayerID: "a", DayMode: ptr(false), VolumeMax: ptr[int64](11)}})
	cache.Observe([]Observation{{PlayerID: "a", DayMode: ptr(false), VolumeMax: ptr[int64](5)}})
	c.add(MismatchHold)
	drain(cache)
	if len(*asked) != 3 {
		t.Fatalf("new disagreement not read: %v", *asked)
	}
}

// The user changed night max in the official app after a confirming read had already
// settled the disagreement; Check player must pick up the new config straight away.
func TestRecheckReadsAgainAfterASettledDisagreement(t *testing.T) {
	reads := map[string]Schedule{"a": schedule(16, 6)}
	cache, c, asked, changes := fixture(t, reads)
	cache.Observe([]Observation{{PlayerID: "a"}})
	drain(cache)
	cache.Observe([]Observation{{PlayerID: "a", DayMode: ptr(false), VolumeMax: ptr[int64](8)}})
	c.add(MismatchHold)
	drain(cache)
	if len(*asked) != 2 {
		t.Fatalf("one confirming read expected: %v", *asked)
	}
	reads["a"] = schedule(16, 8)
	drain(cache)
	if len(*asked) != 2 {
		t.Fatalf("read again without a recheck: %v", *asked)
	}
	before := *changes
	cache.Recheck("a")
	cache.Recheck("gone")
	drain(cache)
	if len(*asked) != 3 || *changes != before+1 || *cache.Get("a").NightMax != 8 {
		t.Fatalf("asked %v, changes %d, schedule %+v", *asked, *changes-before, cache.Get("a"))
	}
}

func TestTheSwitchBetweenDayAndNightIsNotAChange(t *testing.T) {
	cache, c, asked, _ := fixture(t, map[string]Schedule{"a": schedule(16, 11)})
	cache.Observe([]Observation{{PlayerID: "a", DayMode: ptr(true), VolumeMax: ptr[int64](16)}})
	drain(cache)
	// Events carry the night limit before the next status reply says night.
	cache.Observe([]Observation{{PlayerID: "a", DayMode: ptr(true), VolumeMax: ptr[int64](11)}})
	c.add(4 * time.Minute)
	cache.Observe([]Observation{{PlayerID: "a", DayMode: ptr(false), VolumeMax: ptr[int64](11)}})
	c.add(MismatchHold)
	drain(cache)
	if len(*asked) != 1 {
		t.Fatalf("switch caused a read: %v", *asked)
	}
}

func TestSavedSchedulesAndLeavingTheFleet(t *testing.T) {
	cache, _, asked, changes := fixture(t, map[string]Schedule{})
	cache.Saved("a", schedule(16, 11))
	if cache.Get("a") != nil || *changes != 0 {
		t.Fatal("a player outside the fleet was stored")
	}
	cache.Observe([]Observation{{PlayerID: "a"}})
	cache.Saved("a", schedule(16, 11))
	got := cache.Get("a")
	if got == nil || *changes != 1 {
		t.Fatalf("saved schedule missing: %+v", got)
	}
	*got.DayMax = 3
	if *cache.Get("a").DayMax != 16 {
		t.Fatal("Get shares storage with the caller")
	}
	drain(cache)
	if len(*asked) != 0 {
		t.Fatalf("a saved schedule was read again at once: %v", *asked)
	}
	cache.Observe(nil)
	if cache.Get("a") != nil {
		t.Fatal("a player that left the fleet kept its schedule")
	}
}
