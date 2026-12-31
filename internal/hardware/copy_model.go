package hardware

import (
	"encoding/json"
	"kitandbard/internal/yoto"
	"maps"
)

type HardwareCopyRequest struct {
	Revision string `json:"revision"`
	Indices  []int  `json:"indices"`
	TargetID string `json:"target_id"`
}
type HardwareCopyApply struct {
	TargetID string `json:"target_id"`
	Token    string `json:"token"`
}
type HardwareCopyPreview struct {
	Token      string               `json:"token"`
	SourceID   string               `json:"source_id"`
	TargetID   string               `json:"target_id"`
	Added      []HardwareAlarmDraft `json:"added"`
	Duplicates int                  `json:"duplicates"`
	Overlaps   int                  `json:"overlaps"`
	Existing   int                  `json:"existing"`
	Unknown    int                  `json:"unknown"`
}
type copyPlan struct {
	token, sourceID, sourceRevision, targetRevision, sourceHash string
	want                                                        yoto.DeviceConfig
}

func selectedAlarms(cfg yoto.DeviceConfig, indices []int) ([]yoto.Alarm, error) {
	values, ok := alarmStrings(cfg)
	if !ok || len(indices) == 0 || len(indices) > 32 {
		return nil, ErrInvalid
	}
	seen := make(map[int]bool)
	result := make([]yoto.Alarm, 0, len(indices))
	for _, index := range indices {
		if index < 0 || index >= len(values) || seen[index] {
			return nil, ErrInvalid
		}
		seen[index] = true
		a, valid := alarm(values[index])
		if !valid || !copyableAlarm(a) {
			return nil, ErrInvalid
		}
		result = append(result, a)
	}
	return result, nil
}

func copyAlarms(cfg yoto.DeviceConfig, selected []yoto.Alarm) (yoto.DeviceConfig, HardwareCopyPreview, error) {
	values, ok := alarmStrings(cfg)
	if !ok {
		return nil, HardwareCopyPreview{}, ErrInvalid
	}
	want := maps.Clone(cfg)
	preview := HardwareCopyPreview{Existing: len(values), Added: []HardwareAlarmDraft{}}
	for _, raw := range values {
		if entry, known := alarm(raw); !known || entry.Unknown != [2]string{} {
			preview.Unknown++
		}
	}
	for _, entry := range selected {
		if alarmDuplicate(values, entry) {
			preview.Duplicates++
			continue
		}
		if len(values) >= 32 {
			return nil, HardwareCopyPreview{}, ErrInvalid
		}
		if alarmOverlap(values, entry) {
			preview.Overlaps++
		}
		values = append(values, entry.String())
		preview.Added = append(preview.Added, HardwareAlarmDraft{Days: append([]bool(nil), entry.Days[:]...), Time: stringClock(entry.Hour, entry.Minute), Sound: entry.Sound, Volume: entry.Volume, Enabled: entry.Enabled})
	}
	raw, err := json.Marshal(values)
	if err != nil {
		return nil, HardwareCopyPreview{}, ErrInvalid
	}
	want["alarms"] = raw
	return want, preview, nil
}

func alarmDuplicate(values []string, want yoto.Alarm) bool {
	for _, raw := range values {
		if entry, ok := alarm(raw); ok && entry.String() == want.String() {
			return true
		}
	}
	return false
}
func alarmOverlap(values []string, want yoto.Alarm) bool {
	if !want.Enabled {
		return false
	}
	for _, raw := range values {
		entry, err := yoto.ParseAlarm(raw)
		if err != nil || !entry.Enabled || entry.Hour != want.Hour || entry.Minute != want.Minute {
			continue
		}
		for index, on := range want.Days {
			if on && entry.Days[index] {
				return true
			}
		}
	}
	return false
}
