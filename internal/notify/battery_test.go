package notify

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"kitandbard/internal/i18n"
)

func level(v int64) *int64 { return &v }
func flag(v bool) *bool    { return &v }

func english(t *testing.T) *i18n.Catalog {
	t.Helper()
	text, err := i18n.Load("en")
	if err != nil {
		t.Fatal(err)
	}
	return text
}

func TestEveningListsLowPlayersOnce(t *testing.T) {
	w, text, cfg := newBatteryWatch(), english(t), DefaultSettings().Battery
	w.observe([]PlayerBattery{
		{ID: "a", Name: "Mini", Battery: level(18), Charging: flag(false)},
		{ID: "b", Name: "Bedroom", Battery: level(80), Charging: flag(false)},
		{ID: "c", Name: "Attic", Battery: level(10), Charging: flag(true)},
		{ID: "d", Name: "Unknown"},
		{ID: "e", Name: "Hall", Battery: level(30)},
	})
	if got, _ := w.due(at(18, 59), cfg, text); len(got) != 0 {
		t.Fatal("alert before the evening time")
	}
	got, _ := w.due(at(19, 3), cfg, text)
	if len(got) != 1 || got[0].Body != "Plug in before bed: Hall (30%), Mini (18%)." || got[0].Title != "Charge before bed" {
		t.Fatalf("evening: %+v", got)
	}
	if again, _ := w.due(at(19, 10), cfg, text); len(again) != 0 {
		t.Fatal("evening alert repeated")
	}
	fresh := newBatteryWatch()
	if late, _ := fresh.due(at(19, 20), cfg, text); len(late) != 0 {
		t.Fatal("alert sent after its window")
	}
	cfg.Enabled = false
	fresh = newBatteryWatch()
	if off, morning := fresh.due(at(7, 0), cfg, text); len(off) != 0 || morning {
		t.Fatal("disabled battery alerts were due")
	}
}

// logFake serves battery log readings per player.
type logFake map[string][]Reading

func (l logFake) read(_ context.Context, player string, from, to int64) ([]Reading, error) {
	if player == "broken" {
		return nil, errors.New("log unavailable")
	}
	var readings []Reading
	for _, reading := range l[player] {
		if reading.At >= from && reading.At <= to {
			readings = append(readings, reading)
		}
	}
	return readings, nil
}

func ms(hour, minute int) int64 { return at(hour, minute).UnixMilli() }

func TestMorningReadsTheBatteryLogAfterARestart(t *testing.T) {
	s, _ := newService(t, &http.Client{}, &clock{now: at(7, 0)})
	s.opts.History = logFake{
		// Switched off at 21:40 on low battery and never charged.
		"a": {{At: ms(18, 0) - 86400000, Battery: level(40)}, {At: ms(21, 40) - 86400000, Battery: level(18), Charging: flag(false)}},
		// Low in the evening but charged at 23:00.
		"b": {{At: ms(19, 0) - 86400000, Battery: level(12)}, {At: ms(23, 0) - 86400000, Battery: level(13), Charging: flag(true)}},
		// Plenty of charge.
		"c": {{At: ms(20, 0) - 86400000, Battery: level(70)}},
	}.read
	// A fresh service: nothing remembered from the evening.
	s.ObservePlayers([]PlayerBattery{{ID: "a", Name: "Mini"}, {ID: "b", Name: "Bedroom"}, {ID: "c", Name: "Hall"},
		{ID: "d", Name: "Kitchen", Online: true, Battery: level(9), Charging: flag(false)}})
	msg, ok := s.morning(t.Context(), at(7, 0), s.Settings().Battery, s.battery.takeMorning())
	if !ok || msg.Body != "Not charged overnight: Kitchen (9%), Mini (18% at 21:40). Check they have enough charge." {
		t.Fatalf("morning: %+v", msg)
	}
}

func TestMorningFallsBackToWhatItSawLive(t *testing.T) {
	s, _ := newService(t, &http.Client{}, &clock{now: at(19, 0)})
	s.opts.History = logFake{}.read
	s.ObservePlayers([]PlayerBattery{{ID: "broken", Name: "Mini", Online: true, Battery: level(15), Charging: flag(false)},
		{ID: "e", Name: "Hall", Online: true, Battery: level(20), Charging: flag(false)}})
	s.mu.Lock()
	evening, _ := s.battery.due(at(19, 0), s.settings.Battery, s.text)
	s.mu.Unlock()
	if len(evening) != 1 {
		t.Fatal("no evening alert")
	}
	// Overnight Hall charges and both go offline; the log has nothing and Mini's log fails.
	s.ObservePlayers([]PlayerBattery{{ID: "e", Name: "Hall", Charging: flag(true)}})
	s.ObservePlayers([]PlayerBattery{{ID: "broken", Name: "Mini"}, {ID: "e", Name: "Hall"}})
	msg, ok := s.morning(t.Context(), at(7, 0), s.Settings().Battery, s.battery.takeMorning())
	if !ok || msg.Body != "Not charged overnight: Mini (15%). Check they have enough charge." {
		t.Fatalf("morning: %+v", msg)
	}
}

func TestEveryAlertMessageRendersWithoutGaps(t *testing.T) {
	s, _ := newService(t, &http.Client{}, &clock{now: at(12, 0)})
	var bodies []string
	for _, notice := range []string{"dependency_unreachable", "resolver_unreachable", "recovered"} {
		msg, ok := s.systemMessage(notice)
		if !ok {
			t.Fatal(notice)
		}
		bodies = append(bodies, msg.Title, msg.Body)
	}
	bodies = append(bodies, s.text.Text("notify_test_title"), s.text.Text("notify_test_body"), s.levelText("Mini", 5, at(6, 1)))
	for _, body := range bodies {
		if body == "" || strings.ContainsAny(body, "{}") || strings.HasPrefix(body, "notify_") {
			t.Fatalf("unfilled message %q", body)
		}
	}
}
