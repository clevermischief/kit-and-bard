package hardware

import (
	"context"
	"encoding/json"
	"testing"

	"kitandbard/internal/yoto"
)

func TestSavedHeadphoneLimit(t *testing.T) {
	for _, raw := range []string{"true", "false", "", "null", "1", `"off"`} {
		v := project(yoto.DeviceConfig{"headphonesVolumeLimited": json.RawMessage(raw)})
		if raw == "true" || raw == "false" {
			if v.HeadphoneVolumeLimited == nil || *v.HeadphoneVolumeLimited != (raw == "true") {
				t.Fatalf("lost explicit setting %s", raw)
			}
		} else if v.HeadphoneVolumeLimited != nil {
			t.Fatalf("guessed a setting from %q", raw)
		}
	}
}

func TestPeekLeavesAnOpenEditorsRevisionAndTellsTheObserver(t *testing.T) {
	s, f := fixture(t)
	var heard []HardwareView
	s.opts.Observed = func(_ string, v HardwareView) { heard = append(heard, v) }
	view := load(t, s)
	peeked, err := s.Peek(context.Background(), "p")
	if err != nil || peeked.Revision != "" || peeked.DayMax == nil || *peeked.DayMax != 16 || *peeked.NightStarts != "19:00" {
		t.Fatalf("peek = %+v, %v", peeked, err)
	}
	day := 12
	if _, err := s.Change(context.Background(), "p", HardwareChange{Revision: view.Revision, Action: "volume", DayMax: &day, NightMax: peeked.NightMax}); err != nil {
		t.Fatalf("the editor's revision no longer works after a peek: %v", err)
	}
	if len(heard) != 3 || *heard[2].DayMax != 12 {
		t.Fatalf("observer heard %d views (load, peek, saved): %+v", len(heard), heard)
	}
	f.allowed.Store(false)
	if _, err := s.Peek(context.Background(), "p"); err != ErrUnavailable {
		t.Fatalf("a hidden player was read: %v", err)
	}
}
