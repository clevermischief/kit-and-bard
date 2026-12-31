package hardware

import (
	"bytes"
	"encoding/json"
	"maps"
	"slices"
	"strconv"

	"kitandbard/internal/yoto"
)

func prepare(cfg yoto.DeviceConfig, input HardwareChange) (yoto.DeviceConfig, error) {
	next := maps.Clone(cfg)
	switch input.Action {
	case "volume":
		if input.Index != nil || input.Alarm != nil {
			return nil, ErrInvalid
		}
		if err := changeVolume(next, input); err != nil {
			return nil, err
		}
	case "alarm_add", "alarm_update", "alarm_delete":
		if input.DayMax != nil || input.NightMax != nil || input.DayStarts != nil || input.NightStarts != nil {
			return nil, ErrInvalid
		}
		if err := changeAlarm(next, input); err != nil {
			return nil, err
		}
	default:
		return nil, ErrInvalid
	}
	return next, nil
}

func changeVolume(cfg yoto.DeviceConfig, input HardwareChange) error {
	if input.DayMax == nil && input.NightMax == nil && input.DayStarts == nil && input.NightStarts == nil {
		return ErrInvalid
	}
	for key, value := range map[string]*int{"maxVolumeLimit": input.DayMax, "nightMaxVolumeLimit": input.NightMax} {
		if err := setVolume(cfg, key, value); err != nil {
			return err
		}
	}
	for key, value := range map[string]*string{"dayTime": input.DayStarts, "nightTime": input.NightStarts} {
		if err := setClock(cfg, key, value); err != nil {
			return err
		}
	}
	day, night := clock(cfg["dayTime"]), clock(cfg["nightTime"])
	if (input.DayStarts != nil || input.NightStarts != nil) && day != nil && night != nil && *day == *night {
		return ErrInvalid
	}
	return nil
}

func setVolume(cfg yoto.DeviceConfig, key string, value *int) error {
	if value == nil {
		return nil
	}
	if volume(cfg[key]) == nil || *value < 0 || *value > 16 {
		return ErrInvalid
	}
	raw := strconv.Itoa(*value)
	if bytes.HasPrefix(bytes.TrimSpace(cfg[key]), []byte(`"`)) {
		raw = `"` + raw + `"`
	}
	cfg[key] = json.RawMessage(raw)
	return nil
}

func setClock(cfg yoto.DeviceConfig, key string, value *string) error {
	if value == nil {
		return nil
	}
	if clock(cfg[key]) == nil || !validClock(*value) {
		return ErrInvalid
	}
	cfg[key] = json.RawMessage(`"` + *value + `"`)
	return nil
}

func draftAlarm(input *HardwareAlarmDraft) (yoto.Alarm, error) {
	if input == nil || len(input.Days) != 7 || !slices.Contains(input.Days, true) || !validClock(input.Time) || input.Volume < 0 || input.Volume > 16 {
		return yoto.Alarm{}, ErrInvalid
	}
	a := yoto.Alarm{Sound: input.Sound, Volume: input.Volume, Enabled: input.Enabled}
	copy(a.Days[:], input.Days)
	a.Hour, _ = strconv.Atoi(input.Time[:2])
	a.Minute, _ = strconv.Atoi(input.Time[3:])
	if _, valid := alarm(a.String()); !valid {
		return yoto.Alarm{}, ErrInvalid
	}
	return a, nil
}

func changeAlarm(cfg yoto.DeviceConfig, input HardwareChange) error {
	values, supported := alarmStrings(cfg)
	if !supported {
		return ErrInvalid
	}
	index, err := alarmIndex(input, values)
	if err != nil {
		return err
	}
	if input.Action == "alarm_delete" {
		if input.Alarm != nil {
			return ErrInvalid
		}
		values = slices.Delete(values, index, index+1)
	} else {
		values, err = editAlarm(values, index, input.Alarm)
		if err != nil {
			return err
		}
	}
	if values == nil {
		values = []string{}
	}
	raw, err := json.Marshal(values)
	if err != nil {
		return ErrInvalid
	}
	cfg["alarms"] = raw
	return nil
}

func alarmIndex(input HardwareChange, values []string) (int, error) {
	if input.Action == "alarm_add" {
		if input.Index != nil || len(values) >= 32 {
			return -1, ErrInvalid
		}
		return -1, nil
	}
	if input.Index == nil || *input.Index < 0 || *input.Index >= len(values) {
		return -1, ErrInvalid
	}
	if _, editable := alarm(values[*input.Index]); !editable {
		return -1, ErrInvalid
	}
	return *input.Index, nil
}

func editAlarm(values []string, index int, input *HardwareAlarmDraft) ([]string, error) {
	a, err := draftAlarm(input)
	if err != nil {
		return nil, err
	}
	if index < 0 {
		return append(values, a.String()), nil
	}
	previous, _ := alarm(values[index])
	a.Unknown = previous.Unknown
	values[index] = a.String()
	return values, nil
}

// equivalent accepts upstream alarm sorting, but no unrelated config changes.
func equivalent(want, got yoto.DeviceConfig) bool {
	if len(want) != len(got) {
		return false
	}
	for key, expected := range want {
		actual, ok := got[key]
		if !ok {
			return false
		}
		if key == "alarms" {
			if equalAlarms(expected, actual) {
				continue
			}
		}
		var left, right bytes.Buffer
		if json.Compact(&left, expected) != nil || json.Compact(&right, actual) != nil || !bytes.Equal(left.Bytes(), right.Bytes()) {
			return false
		}
	}
	return true
}

func equalAlarms(left, right json.RawMessage) bool {
	var a, b []string
	if json.Unmarshal(left, &a) != nil || json.Unmarshal(right, &b) != nil {
		return false
	}
	slices.Sort(a)
	slices.Sort(b)
	return slices.Equal(a, b)
}
