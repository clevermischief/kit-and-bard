package hardware

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestAlarmCRUDPreservesUnknownFieldsAndOtherAlarms(t *testing.T) {
	s, f := fixture(t)
	v := load(t, s)
	draft := HardwareAlarmDraft{Days: []bool{false, false, false, false, false, true, true}, Time: "20:30", Sound: "j07m0", Volume: 2, Enabled: true}
	after, err := s.Change(t.Context(), "p", HardwareChange{Revision: v.Revision, Action: "alarm_update", Index: pointer(0), Alarm: &draft})
	if err != nil || after.Alarms[0].Setting.Time != "20:30" {
		t.Fatal("alarm edit failed", err)
	}
	values, _ := alarmStrings(f.cfg)
	if values[0] != "0000011,2030,j07m0,keep,unknown,2,1" {
		t.Fatal("unknown alarm fields lost")
	}
	draft.Time = "06:00"
	draft.Enabled = false
	after, err = s.Change(t.Context(), "p", HardwareChange{Revision: after.Revision, Action: "alarm_add", Alarm: &draft})
	if err != nil || len(after.Alarms) != 2 {
		t.Fatal("alarm add failed")
	}
	after, err = s.Change(t.Context(), "p", HardwareChange{Revision: after.Revision, Action: "alarm_delete", Index: pointer(0)})
	if err != nil || len(after.Alarms) != 1 || after.Alarms[0].Setting.Time != "06:00" {
		t.Fatal("alarm delete failed")
	}
	after, err = s.Change(t.Context(), "p", HardwareChange{Revision: after.Revision, Action: "alarm_delete", Index: pointer(0)})
	if err != nil || len(after.Alarms) != 0 || string(f.cfg["alarms"]) != "[]" || string(f.cfg["nightMaxVolumeLimit"]) != `"4"` {
		t.Fatal("last alarm delete reset unrelated field")
	}
}

// A library card as the sound is an ordinary, copyable alarm; the shortcut form
// with a chapter path stays opaque.
func TestCardAlarmIsEditableAndCopyable(t *testing.T) {
	s, f := fixture(t)
	f.cfg["alarms"] = json.RawMessage(`["1000000,0414,7T89G,,,3,1","1000000,0415,8S26q/03/01,,,3,1"]`)
	v := load(t, s)
	if !v.Alarms[0].Editable || !v.Alarms[0].Copyable || v.Alarms[0].Setting.Sound != "7T89G" || v.Alarms[1].Editable {
		t.Fatal("card alarm projection", v.Alarms)
	}
	draft := v.Alarms[0].Setting
	draft.Sound = "8S26q"
	if _, err := s.Change(t.Context(), "p", HardwareChange{Revision: v.Revision, Action: "alarm_update", Index: pointer(0), Alarm: &draft}); err != nil {
		t.Fatal(err)
	}
	if values, _ := alarmStrings(f.cfg); values[0] != "1000000,0414,8S26q,,,3,1" || values[1] != "1000000,0415,8S26q/03/01,,,3,1" {
		t.Fatal(values)
	}
}

func TestUnsupportedFieldsAndAlarmsAreNotInventedOrDropped(t *testing.T) {
	s, f := fixture(t)
	delete(f.cfg, "nightMaxVolumeLimit")
	f.cfg["maxVolumeLimit"] = json.RawMessage(`null`)
	f.cfg["alarms"] = json.RawMessage(`["new-private-format","1111100,0700,new-sound,,,4,0"]`)
	v := load(t, s)
	if v.DayMax != nil || v.NightMax != nil || v.Alarms[0].Editable || v.Alarms[1].Editable || v.Alarms[0].Setting.Sound != "" {
		t.Fatal("unsupported data exposed/editable")
	}
	for _, input := range []HardwareChange{{Action: "volume", DayMax: pointer(0)}, {Action: "volume", NightMax: pointer(8)}, {Action: "alarm_delete", Index: pointer(0)}} {
		input.Revision = v.Revision
		if _, err := s.Change(t.Context(), "p", input); !errors.Is(err, ErrInvalid) {
			t.Fatal("unsupported mutation allowed")
		}
	}
	if f.writes != 0 {
		t.Fatal("unsafe write")
	}
}

func TestVolumeAndAlarmValidation(t *testing.T) {
	s, f := fixture(t)
	v := load(t, s)
	for _, input := range []HardwareChange{{Action: "volume", DayMax: pointer(-1)}, {Action: "volume", NightMax: pointer(17)}, {Action: "volume", DayStarts: pointer("24:00")}, {Action: "volume", DayStarts: pointer("19:00")},
		{Action: "volume", DayMax: pointer(8), Index: pointer(0)}, {Action: "alarm_delete", Index: pointer(-1)}, {Action: "alarm_update", Index: pointer(3)}, {Action: "alarm_add", Alarm: &HardwareAlarmDraft{}},
		{Action: "alarm_add", Alarm: &HardwareAlarmDraft{Days: []bool{true, true, true, true, true, true, true}, Time: "07:00", Sound: "not/a-card", Volume: 4}}} {
		input.Revision = v.Revision
		if _, err := s.Change(t.Context(), "p", input); !errors.Is(err, ErrInvalid) {
			t.Fatal("invalid mutation allowed")
		}
	}
	if f.writes != 0 || f.snapshots != 0 {
		t.Fatal("invalid request touched player/snapshots")
	}
}

func TestAlarmSortingIsAcceptedButOtherChangesAreNot(t *testing.T) {
	_, f := fixture(t)
	left := f.cfg
	right := mapClone(left)
	left["alarms"] = json.RawMessage(`["0000001,0400,4OD25,,,1,0","0000001,0300,4OD25,,,1,0"]`)
	right["alarms"] = json.RawMessage(`["0000001,0300,4OD25,,,1,0","0000001,0400,4OD25,,,1,0"]`)
	if !equivalent(left, right) {
		t.Fatal("server alarm sorting rejected")
	}
	right["dayTime"] = json.RawMessage(`"11:00"`)
	if equivalent(left, right) {
		t.Fatal("unrelated changed field accepted")
	}
}

func mapClone(cfg map[string]json.RawMessage) map[string]json.RawMessage {
	result := make(map[string]json.RawMessage, len(cfg))
	for key, value := range cfg {
		result[key] = value
	}
	return result
}

func TestOversizedConfigIsRejectedWithoutTruncatingOrWriting(t *testing.T) {
	s, f := fixture(t)
	raw, err := json.Marshal(strings.Repeat("x", maxConfigBytes))
	if err != nil {
		t.Fatal(err)
	}
	f.cfg["largeFutureField"] = raw
	if _, err := s.Load(t.Context(), "p"); !errors.Is(err, ErrUnavailable) {
		t.Fatal("oversized config accepted")
	}
	if f.writes != 0 || f.snapshots != 0 {
		t.Fatal("oversized config touched storage/player")
	}
}
