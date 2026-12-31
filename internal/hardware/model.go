// Package hardware edits verified player settings through full-block writes.
package hardware

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
	"strconv"

	"kitandbard/internal/yoto"
)

var (
	ErrInvalid     = errors.New("invalid hardware settings")
	ErrConflict    = errors.New("hardware settings changed; reload required")
	ErrUnavailable = errors.New("hardware settings unavailable")
	ErrUncertain   = errors.New("hardware save outcome uncertain; reload required")
)

const maxConfigBytes = 128 << 10

func validConfig(cfg yoto.DeviceConfig) bool {
	raw, err := json.Marshal(cfg)
	return err == nil && len(cfg) > 0 && len(cfg) <= 256 && len(raw) <= maxConfigBytes
}

type HardwareAlarmDraft struct {
	Days    []bool `json:"days"`
	Time    string `json:"time"`
	Sound   string `json:"sound"`
	Volume  int    `json:"volume"`
	Enabled bool   `json:"enabled"`
}

type HardwareAlarm struct {
	Copyable bool               `json:"copyable,omitempty"`
	Index    int                `json:"index"`
	Editable bool               `json:"editable"`
	Setting  HardwareAlarmDraft `json:"setting"`
}

type HardwareView struct {
	HeadphoneVolumeLimited *bool           `json:"headphone_volume_limited,omitempty"`
	UndoStatus             string          `json:"undo_status,omitempty"`
	UndoAt                 int64           `json:"undo_at,omitempty"`
	PlayerID               string          `json:"player_id"`
	Revision               string          `json:"revision"`
	ReadAt                 int64           `json:"read_at"`
	DayMax                 *int            `json:"day_max"`
	NightMax               *int            `json:"night_max"`
	DayStarts              *string         `json:"day_starts"`
	NightStarts            *string         `json:"night_starts"`
	AlarmsSupported        bool            `json:"alarms_supported"`
	Alarms                 []HardwareAlarm `json:"alarms"`
}

type HardwareChange struct {
	Revision    string              `json:"revision"`
	Action      string              `json:"action"`
	DayMax      *int                `json:"day_max,omitempty"`
	NightMax    *int                `json:"night_max,omitempty"`
	DayStarts   *string             `json:"day_starts,omitempty"`
	NightStarts *string             `json:"night_starts,omitempty"`
	Index       *int                `json:"index,omitempty"`
	Alarm       *HardwareAlarmDraft `json:"alarm,omitempty"`
}

func volume(raw json.RawMessage) *int {
	if len(raw) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return nil
	}
	var n int
	if json.Unmarshal(raw, &n) != nil {
		var text string
		if json.Unmarshal(raw, &text) != nil {
			return nil
		}
		parsed, err := strconv.Atoi(text)
		if err != nil || strconv.Itoa(parsed) != text {
			return nil
		}
		n = parsed
	}
	if n < 0 || n > 16 {
		return nil
	}
	return &n
}

func clock(raw json.RawMessage) *string {
	var value string
	if json.Unmarshal(raw, &value) != nil || !validClock(value) {
		return nil
	}
	return &value
}

func validClock(value string) bool {
	if len(value) != 5 || value[2] != ':' {
		return false
	}
	for _, pos := range []int{0, 1, 3, 4} {
		if value[pos] < '0' || value[pos] > '9' {
			return false
		}
	}
	hour, _ := strconv.Atoi(value[:2])
	minute, _ := strconv.Atoi(value[3:])
	return hour < 24 && minute < 60
}

func alarmStrings(cfg yoto.DeviceConfig) ([]string, bool) {
	var values []string
	raw, exists := cfg["alarms"]
	if !exists || string(raw) == "null" || json.Unmarshal(raw, &values) != nil || len(values) > 100 {
		return nil, false
	}
	return values, true
}

// alarm recognises an entry whose sound is a preset or a card ID. Anything else,
// such as a sound with a chapter path, stays opaque and is preserved as read.
func alarm(raw string) (yoto.Alarm, bool) {
	a, err := yoto.ParseAlarm(raw)
	if err != nil || a.Hour < 0 || a.Minute < 0 || !yoto.ValidCardID(a.Sound) {
		return yoto.Alarm{}, false
	}
	return a, true
}

func project(cfg yoto.DeviceConfig) HardwareView {
	v := HardwareView{DayMax: volume(cfg["maxVolumeLimit"]), NightMax: volume(cfg["nightMaxVolumeLimit"]),
		DayStarts: clock(cfg["dayTime"]), NightStarts: clock(cfg["nightTime"]), Alarms: []HardwareAlarm{}}
	var limited *bool
	if json.Unmarshal(cfg["headphonesVolumeLimited"], &limited) == nil {
		v.HeadphoneVolumeLimited = limited
	}
	values, ok := alarmStrings(cfg)
	v.AlarmsSupported = ok
	for index, raw := range values {
		a, editable := alarm(raw)
		row := HardwareAlarm{Index: index, Editable: editable, Setting: HardwareAlarmDraft{Days: []bool{}}}
		row.Copyable = editable && copyableAlarm(a)
		if editable {
			row.Setting = HardwareAlarmDraft{Days: append([]bool(nil), a.Days[:]...), Time: stringClock(a.Hour, a.Minute), Sound: a.Sound, Volume: a.Volume, Enabled: a.Enabled}
		}
		v.Alarms = append(v.Alarms, row)
	}
	return v
}

func copyableAlarm(a yoto.Alarm) bool {
	return a.Unknown == [2]string{} && slices.Contains(a.Days[:], true)
}

func stringClock(hour, minute int) string {
	return string([]byte{'0' + byte(hour/10), '0' + byte(hour%10), ':', '0' + byte(minute/10), '0' + byte(minute%10)})
}
