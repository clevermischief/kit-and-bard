package yoto

import (
	"fmt"
	"strconv"
	"strings"
)

// Alarm is one entry of config.alarms in GET /device-v2/{id}/config, a string like
// "0010000,0800,4OD25,,,8,1".
type Alarm struct {
	Days    [7]bool   // Monday first
	Hour    int       // 0-23
	Minute  int       // 0-59
	Sound   string    // one of AlarmSounds, or a library card ID
	Unknown [2]string // fields 4 and 5, always empty so far; carried as read
	Volume  int       // 0-AlarmVolumeMax
	Enabled bool
}

// AlarmVolumeMax is the top of the alarm volume scale; the Yoto app gives a new alarm 8.
const AlarmVolumeMax = 16

// AlarmSound is one of the preset sounds the Yoto app offers for an alarm.
type AlarmSound struct {
	ID   string
	Name string
}

// AlarmSounds returns the app's presets in its order; the first is the default. The app offers
// no library card, although a card ID written as the sound plays that card.
func AlarmSounds() []AlarmSound {
	return []AlarmSound{
		{"4OD25", "Wake with Jake"},
		{"b0Teo", "Yoto Radio"},
		{"5IUN7", "Surf's Up"},
		{"5WsQg", "Fanfare"},
		{"5rJ03", "Yoto Sleep Radio"},
		{"hCIKn", "Harp Rise"},
		{"2QnKe", "Time for School"},
		{"j07m0", "Time for Bed"},
	}
}

// ParseAlarm decodes one alarm string, rejecting any shape not seen on a player.
func ParseAlarm(s string) (Alarm, error) {
	f := strings.Split(s, ",")
	if len(f) != 7 {
		return Alarm{}, fmt.Errorf("alarm %q: %d fields, want 7", s, len(f))
	}
	var a Alarm
	if len(f[0]) != 7 || strings.Trim(f[0], "01") != "" {
		return Alarm{}, fmt.Errorf("alarm %q: days must be 7 digits 0 or 1", s)
	}
	for i, c := range f[0] {
		a.Days[i] = c == '1'
	}
	var err error
	if a.Hour, a.Minute, err = parseHHMM(f[1]); err != nil {
		return Alarm{}, fmt.Errorf("alarm %q: %w", s, err)
	}
	if a.Sound = f[2]; a.Sound == "" {
		return Alarm{}, fmt.Errorf("alarm %q: no sound", s)
	}
	a.Unknown = [2]string{f[3], f[4]}
	if a.Volume, err = strconv.Atoi(f[5]); err != nil || a.Volume < 0 || a.Volume > AlarmVolumeMax {
		return Alarm{}, fmt.Errorf("alarm %q: volume must be 0-%d", s, AlarmVolumeMax)
	}
	if f[6] != "0" && f[6] != "1" {
		return Alarm{}, fmt.Errorf("alarm %q: enabled must be 0 or 1", s)
	}
	a.Enabled = f[6] == "1"
	return a, nil
}

func parseHHMM(s string) (hour, minute int, err error) {
	n, convErr := strconv.Atoi(s)
	if len(s) != 4 || convErr != nil || n/100 > 23 || n%100 > 59 {
		return 0, 0, fmt.Errorf("time %q must be HHMM, 24-hour", s)
	}
	return n / 100, n % 100, nil
}

// String encodes the alarm in the player's format.
func (a Alarm) String() string {
	var days [7]byte
	for i, on := range a.Days {
		days[i] = '0'
		if on {
			days[i] = '1'
		}
	}
	enabled := "0"
	if a.Enabled {
		enabled = "1"
	}
	return fmt.Sprintf("%s,%02d%02d,%s,%s,%s,%d,%s",
		days[:], a.Hour, a.Minute, a.Sound, a.Unknown[0], a.Unknown[1], a.Volume, enabled)
}
