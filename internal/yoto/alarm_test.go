package yoto

import "testing"

func TestAlarmRoundTrip(t *testing.T) {
	// Every string read from the minie in session C, plus the legacy fixtures.
	for _, s := range []string{
		"1111100,0710,4OD25,,,8,1", "0000011,0645,2QnKe,,,3,0", "1000000,0900,b0Teo,,,13,1",
		"0010000,0800,j07m0,,,8,1", "1111100,0710,4OD25,,,11,0", "0000001,2010,b0Teo,,,16,1",
	} {
		a, err := ParseAlarm(s)
		if err != nil {
			t.Fatal(err)
		}
		if got := a.String(); got != s {
			t.Errorf("round trip %q -> %q", s, got)
		}
	}
}

func TestParseAlarmFields(t *testing.T) {
	a, err := ParseAlarm("0000011,0645,2QnKe,,,3,0")
	if err != nil {
		t.Fatal(err)
	}
	want := Alarm{Days: [7]bool{5: true, 6: true}, Hour: 6, Minute: 45, Sound: "2QnKe", Volume: 3}
	if a != want {
		t.Errorf("got %+v, want %+v", a, want)
	}
}

func TestParseAlarmRejects(t *testing.T) {
	for _, s := range []string{
		"", "1", "1111100,0710,4OD25,,,8", "1111100,0710,4OD25,,,8,1,x",
		"111110,0710,4OD25,,,8,1", "1111102,0710,4OD25,,,8,1",
		"1111100,710,4OD25,,,8,1", "1111100,2400,4OD25,,,8,1", "1111100,0760,4OD25,,,8,1", "1111100,07:1,4OD25,,,8,1",
		"1111100,0710,,,,8,1", "1111100,0710,4OD25,,,17,1", "1111100,0710,4OD25,,,-1,1",
		"1111100,0710,4OD25,,,8,2",
	} {
		if _, err := ParseAlarm(s); err == nil {
			t.Errorf("ParseAlarm(%q) accepted", s)
		}
	}
}

func TestAlarmSoundsDefaultFirst(t *testing.T) {
	if s := AlarmSounds(); s[0].ID != "4OD25" || len(s) != 8 {
		t.Errorf("presets = %v", s)
	}
}
