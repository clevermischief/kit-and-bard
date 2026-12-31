package yoto

import (
	"errors"
	"testing"
	"time"
)

func intPtr(n int) *int { return &n }

func TestCardStart(t *testing.T) {
	tests := []struct {
		name    string
		req     CardStartRequest
		want    string
		wantErr error
	}{
		{"card only", CardStartRequest{CardID: "cardB"}, `{"uri":"https://yoto.io/cardB"}`, nil},
		{"chapter and track", CardStartRequest{CardID: "cardB", ChapterKey: "15", TrackKey: "15"},
			`{"uri":"https://yoto.io/cardB","chapterKey":"15","trackKey":"15"}`, nil},
		{"seek to zero is sent", CardStartRequest{CardID: "cardA", ChapterKey: "a", TrackKey: "b", SecondsIn: intPtr(0)},
			`{"uri":"https://yoto.io/cardA","chapterKey":"a","trackKey":"b","secondsIn":0}`, nil},
		{"chapter without track stops firmware", CardStartRequest{CardID: "cardB", ChapterKey: "15"}, "", ErrChapterNeedsTrack},
		{"empty card", CardStartRequest{}, "", ErrInvalidCardID},
		{"card with slash", CardStartRequest{CardID: "ab/cd"}, "", ErrInvalidCardID},
		{"negative position", CardStartRequest{CardID: "x", SecondsIn: intPtr(-1)}, "", ErrOutOfRange},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd, err := CardStart(tt.req)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr != nil {
				return
			}
			assertPayload(t, cmd, tt.want)
			if got := cmd.Topic("dev-v3-1"); got != "device/dev-v3-1/command/card/start" {
				t.Errorf("topic = %s", got)
			}
		})
	}
}

func TestSetAmbientRefusesMinis(t *testing.T) {
	for _, pt := range []string{"mini", "minie"} {
		if _, err := SetAmbient(pt, 255, 0, 0); !errors.Is(err, ErrNoNightLight) {
			t.Errorf("%s: err = %v, want ErrNoNightLight", pt, err)
		}
	}
	cmd, err := SetAmbient("v3", 255, 106, 0)
	if err != nil {
		t.Fatal(err)
	}
	assertPayload(t, cmd, `{"r":255,"g":106,"b":0}`)
}

func TestSetVolume(t *testing.T) {
	for _, bad := range []int{-1, 101} {
		if _, err := SetVolume(bad); !errors.Is(err, ErrOutOfRange) {
			t.Errorf("volume %d: err = %v", bad, err)
		}
	}
	cmd, err := SetVolume(50)
	if err != nil {
		t.Fatal(err)
	}
	assertPayload(t, cmd, `{"volume":50}`)
}

func TestSetSleepTimer(t *testing.T) {
	if _, err := SetSleepTimer(12*time.Hour + time.Second); !errors.Is(err, ErrOutOfRange) {
		t.Errorf("over 12h: err = %v", err)
	}
	cmd, err := SetSleepTimer(30 * time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	assertPayload(t, cmd, `{"seconds":1800}`)
}

func TestArgumentlessCommandsSendEmptyObject(t *testing.T) {
	for _, cmd := range []Command{Pause(), Resume(), Stop(), StatusRequest(), EventsRequest()} {
		assertPayload(t, cmd, `{}`)
	}
}

func assertPayload(t *testing.T, cmd Command, want string) {
	t.Helper()
	got, err := cmd.Payload()
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Errorf("%s payload = %s, want %s", cmd.Name, got, want)
	}
}
