package zone

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
	_ "time/tzdata" // fixed zone data, so tests do not depend on the host
)

type memory map[string]json.RawMessage

func (m memory) Setting(_ context.Context, key string) (json.RawMessage, bool, error) {
	raw, ok := m[key]
	return raw, ok, nil
}

func (m memory) PutSetting(_ context.Context, key string, raw json.RawMessage) error {
	m[key] = raw
	return nil
}

func TestChoiceIsSavedAndFollowsTheServerWhenCleared(t *testing.T) {
	store := memory{}
	z, err := New(t.Context(), store, time.UTC)
	if err != nil || z.Location() != time.UTC || z.Choice() != (Choice{Server: "UTC", ServerSet: true}) {
		t.Fatal(err, z.Choice())
	}
	if _, err := z.Set(t.Context(), "America/New_York"); err != nil || z.Location().String() != "America/New_York" {
		t.Fatal(err)
	}
	again, err := New(t.Context(), store, time.UTC)
	if err != nil || again.Choice().Timezone != "America/New_York" {
		t.Fatal("choice not kept", err)
	}
	if _, err := again.Set(t.Context(), ""); err != nil || again.Location() != time.UTC {
		t.Fatal("clearing did not follow the server", err)
	}
}

func TestOnlyIANANamesAreAccepted(t *testing.T) {
	z, _ := New(t.Context(), memory{}, time.UTC)
	for _, name := range []string{"Local", "Mars/Olympus", "america/new_york", "../etc/passwd", "+05:00"} {
		if _, err := z.Set(t.Context(), name); !errors.Is(err, ErrInvalid) {
			t.Fatal("accepted", name)
		}
	}
	broken := memory{SettingsKey: json.RawMessage(`"Nowhere/Gone"`)}
	if z, err := New(t.Context(), broken, time.UTC); err != nil || z.Location() != time.UTC {
		t.Fatal("a saved name that no longer loads must fall back to the server's", err)
	}
}

func TestServerSetOnlyWhenTZNamesTheZone(t *testing.T) {
	z, err := New(t.Context(), memory{}, time.Local)
	if err != nil || z.Choice().ServerSet {
		t.Fatalf("time.Local reported as set by TZ: %+v %v", z.Choice(), err)
	}
	// TZ=Europe/Berlin: time.Local carries the same name, so only identity tells them apart.
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	if z, err := New(t.Context(), memory{}, berlin); err != nil || !z.Choice().ServerSet {
		t.Fatalf("a zone named by TZ reported as unset: %+v %v", z.Choice(), err)
	}
}
