package apikey

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestCleanNormalisesAndRejects(t *testing.T) {
	j, err := Key{Name: "  Kitchen ", Players: []string{"b", "a", "b"}, Cards: []string{"c2", "c1", "c2"},
		Permissions: []string{"volume", "play"}, Origins: []string{"http://dash.lan:8123"}}.clean()
	if err != nil || j.Name != "Kitchen" || !slices.Equal(j.Players, []string{"a", "b"}) || !slices.Equal(j.Cards, []string{"c2", "c1"}) ||
		!slices.Equal(j.Permissions, []string{"play", "volume"}) {
		t.Fatal(j, err)
	}
	all, err := Key{Name: "All", AllPlayers: true, Players: []string{"a"}, AllCards: true, Cards: []string{"c1"}}.clean()
	if err != nil || len(all.Players) != 0 || len(all.Cards) != 0 || all.Schedule == nil || all.Origins == nil {
		t.Fatal("all players/cards should drop the lists", all, err)
	}
	for name, bad := range map[string]Key{
		"empty name":     {Name: " "},
		"control char":   {Name: "a\nb"},
		"unknown ctrl":   {Name: "a", Permissions: []string{"settings"}},
		"bad card":       {Name: "a", Cards: []string{"../x"}},
		"origin path":    {Name: "a", Origins: []string{"http://dash.lan/x"}},
		"origin scheme":  {Name: "a", Origins: []string{"ftp://dash.lan"}},
		"origin case":    {Name: "a", Origins: []string{"http://Dash.lan"}},
		"no days":        {Name: "a", Schedule: []Opening{{Days: 0, From: 0, To: 60}}},
		"empty window":   {Name: "a", Schedule: []Opening{{Days: 1, From: 60, To: 60}}},
		"minute too big": {Name: "a", Schedule: []Opening{{Days: 1, From: 1440, To: 60}}},
	} {
		if _, err := bad.clean(); !errors.Is(err, ErrInvalid) {
			t.Error(name, err)
		}
	}
}

func TestOpenFollowsScheduleTimezoneAndPause(t *testing.T) {
	loc := time.FixedZone("home", -5*3600)
	// The test clock starts on a Monday.
	at := func(day, hour, minute int) time.Time { return time.Date(2026, 11, 23+day, hour, minute, 0, 0, loc) }
	weekdays := Key{Schedule: []Opening{{Days: 0b0011111, From: 7 * 60, To: 19 * 60}}}
	if !weekdays.Open(at(0, 7, 0), loc) || weekdays.Open(at(0, 19, 0), loc) || weekdays.Open(at(5, 12, 0), loc) {
		t.Fatal("weekday window wrong")
	}
	// 02:00 local time is 07:00 UTC: closed locally, open if the timezone were ignored.
	if weekdays.Open(at(0, 2, 0), loc) || !weekdays.Open(at(0, 2, 0), time.UTC) {
		t.Fatal("timezone ignored")
	}
	// Friday 20:00 until Saturday 01:00.
	late := Key{Schedule: []Opening{{Days: 1 << 4, From: 20 * 60, To: 60}}}
	if !late.Open(at(4, 21, 0), loc) || !late.Open(at(5, 0, 30), loc) || late.Open(at(5, 1, 0), loc) || late.Open(at(3, 0, 30), loc) {
		t.Fatal("past-midnight window wrong")
	}
	if (Key{}).Open(at(0, 3, 0), loc) != true || (Key{Paused: true}).Open(at(0, 3, 0), loc) {
		t.Fatal("always/paused wrong")
	}
}

type fakeStore struct {
	saved   Key
	hash    string
	sealed  string
	touched int
}

func (f *fakeStore) Keys(context.Context) ([]Key, error) {
	j := f.saved
	j.SecretHash, j.SecretSealed = f.hash, f.sealed
	return []Key{j}, nil
}
func (f *fakeStore) KeyBySecret(_ context.Context, hash string) (Key, error) {
	if hash != f.hash {
		return Key{}, ErrNotFound
	}
	return f.saved, nil
}
func (f *fakeStore) KeyByID(_ context.Context, id int64) (Key, error) {
	if id != f.saved.ID || f.hash == "" {
		return Key{}, ErrNotFound
	}
	j := f.saved
	j.SecretHash = f.hash
	return j, nil
}
func (f *fakeStore) CreateKey(_ context.Context, j Key, key StoredSecret) (Key, error) {
	j.ID, j.Revision, f.saved, f.hash, f.sealed = 1, 1, j, key.Hash, key.Sealed
	f.saved.ID = 1
	return j, nil
}
func (f *fakeStore) UpdateKey(_ context.Context, j Key) (Key, error) { return j, nil }
func (f *fakeStore) RotateKey(_ context.Context, _ int64, key StoredSecret) (Key, error) {
	f.hash, f.sealed = key.Hash, key.Sealed
	return f.saved, nil
}
func (f *fakeStore) DeleteKey(context.Context, int64) error { return nil }
func (f *fakeStore) TouchKey(_ context.Context, _, at int64, ip string) error {
	f.touched++
	f.saved.LastUsedAt, f.saved.LastUsedIP = at, ip
	return nil
}

func sequence(n int) []byte {
	out := make([]byte, n)
	for i := range out {
		out[i] = byte(i)
	}
	return out
}

func testService(t *testing.T) (*Service, *fakeStore) {
	t.Helper()
	store := &fakeStore{}
	now := time.UnixMilli(1_000_000)
	known := func(ids ...string) Lookup {
		return func(context.Context) (func(string) bool, error) {
			return func(id string) bool { return slices.Contains(ids, id) }, nil
		}
	}
	s, err := New(Options{Store: store, Players: known("p1"), Cards: known("c1"), Random: bytes.NewReader(sequence(64)), Now: func() time.Time { return now },
		Sealer: testSealer(t)})
	if err != nil {
		t.Fatal(err)
	}
	return s, store
}

func TestServiceChecksPlayersAndCards(t *testing.T) {
	s, _ := testService(t)
	if _, _, err := s.Create(t.Context(), Key{Name: "a", Players: []string{"p9"}}); !errors.Is(err, ErrInvalid) {
		t.Fatal("unknown player accepted", err)
	}
	if _, _, err := s.Create(t.Context(), Key{Name: "a", Cards: []string{"c9"}}); !errors.Is(err, ErrCard) {
		t.Fatal("card outside library accepted", err)
	}
}

func TestServiceSecretsAreHashedTouchedAndRotated(t *testing.T) {
	s, store := testService(t)
	ctx := t.Context()
	_, secret, err := s.Create(ctx, Key{Name: "a", Players: []string{"p1"}, Cards: []string{"c1"}, Permissions: AllControls()})
	if err != nil || !ValidSecret(secret) || store.hash == secret || store.hash != hashSecret(secret) {
		t.Fatal("secret must be returned once and stored hashed", err)
	}
	for range 2 {
		if _, err := s.Authenticate(ctx, secret, "192.168.1.20"); err != nil || store.touched != 1 {
			t.Fatal("touched more than once a minute", err, store.touched)
		}
	}
	for _, bad := range []string{"", "short", secret + "x", secret[:42] + "!"} {
		if _, err := s.Authenticate(ctx, bad, "192.168.1.20"); !errors.Is(err, ErrNotFound) {
			t.Fatal("malformed secret accepted", bad)
		}
	}
	if _, rotated, err := s.Rotate(ctx, 1); err != nil || rotated == secret {
		t.Fatal(err)
	}
	if _, err := s.Authenticate(ctx, secret, "192.168.1.20"); !errors.Is(err, ErrNotFound) {
		t.Fatal("old secret works after rotation")
	}
}

func TestArtPassFollowsTheSecret(t *testing.T) {
	ctx := context.Background()
	s, store := testService(t)
	made, _, err := s.Create(ctx, Key{Name: "Kitchen", AllPlayers: true, AllCards: true, Permissions: AllControls()})
	if err != nil {
		t.Fatal(err)
	}
	made.SecretHash = store.hash
	pass := made.ArtPass()
	if j, err := s.ArtAccess(ctx, pass); err != nil || j.ID != made.ID {
		t.Fatalf("ArtAccess(%q) = %+v, %v", pass, j, err)
	}
	if strings.Contains(pass, store.hash[:16]) {
		t.Fatal("the pass shows the stored hash")
	}
	for _, wrong := range []string{"", "1", "1-", "x-" + pass[2:], "1-" + strings.Repeat("0", 32), "2" + pass[1:], pass + "0"} {
		if _, err := s.ArtAccess(ctx, wrong); !errors.Is(err, ErrNotFound) {
			t.Errorf("ArtAccess(%q) = %v, want ErrNotFound", wrong, err)
		}
	}
	if _, _, err := s.Rotate(ctx, made.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ArtAccess(ctx, pass); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a rotated secret still admits the old pass: %v", err)
	}
}

func TestRetainedOpaqueReferenceDoesNotBlockEditing(t *testing.T) {
	service, store := testService(t)
	j, _, err := service.Create(t.Context(), Key{Name: "Family", Cards: []string{"c1"}})
	if err != nil {
		t.Fatal(err)
	}
	store.saved.Cards = []string{"Old-ref", "c1"}
	j.Cards = store.saved.Cards
	saved, err := service.Update(t.Context(), j)
	if err != nil || !slices.Equal(saved.Cards, j.Cards) {
		t.Fatal(saved, err)
	}
	j.Cards = append(j.Cards, "New_ref")
	if _, err = service.Update(t.Context(), j); !errors.Is(err, ErrInvalid) {
		t.Fatal("new opaque reference accepted", err)
	}
}

func TestNewKeysArePrefixedAndOldKeysStillValid(t *testing.T) {
	s, _ := testService(t)
	_, secret, err := s.Create(t.Context(), Key{Name: "Speaker bridge", Preset: PresetSpeakerBridge, AllPlayers: true, AllCards: true,
		Permissions: PresetPermissions(PresetSpeakerBridge)})
	if err != nil || !strings.HasPrefix(secret, SecretPrefix) || !ValidSecret(secret) {
		t.Fatal("a new key must carry the prefix", secret, err)
	}
	if !ValidSecret(strings.TrimPrefix(secret, SecretPrefix)) {
		t.Fatal("a key made before the prefix must still be accepted")
	}
}

func TestKeyNotesItsAddressAndStopsAtExpiry(t *testing.T) {
	s, store := testService(t)
	ctx := t.Context()
	_, secret, err := s.Create(ctx, Key{Name: "a", AllPlayers: true, AllCards: true, Permissions: []string{PermPlayersRead}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Authenticate(ctx, secret, "192.168.1.20"); err != nil || store.saved.LastUsedIP != "192.168.1.20" {
		t.Fatal("first use must note the address", err, store.saved.LastUsedIP)
	}
	if _, err := s.Authenticate(ctx, secret, "192.168.1.21"); err != nil || store.touched != 2 || store.saved.LastUsedIP != "192.168.1.21" {
		t.Fatal("a new address must be noted at once", store.touched, store.saved.LastUsedIP)
	}
	store.saved.ExpiresAt = 1 // long past
	if _, err := s.Authenticate(ctx, secret, "192.168.1.21"); !errors.Is(err, ErrExpired) {
		t.Fatal("an expired key still works", err)
	}
}

func TestPresetsAndThePagePermission(t *testing.T) {
	for _, preset := range Presets() {
		for _, p := range PresetPermissions(preset) {
			if !slices.Contains(AllPermissions(), p) {
				t.Fatal(preset, "switches on an unknown permission", p)
			}
		}
	}
	jukebox := PresetPermissions(PresetJukebox)
	for _, want := range append(AllControls(), PermPlayersRead, PermCardsRead, PermPeopleRead, PermPageJukebox) {
		if !slices.Contains(jukebox, want) {
			t.Fatal("the jukebox preset lost", want)
		}
	}
	if _, err := (Key{Name: "a", Permissions: []string{PermPageJukebox}}).clean(); !errors.Is(err, ErrInvalid) {
		t.Fatal("the jukebox page needs players and cards to show")
	}
	if _, err := (Key{Name: "a", Preset: "admin"}).clean(); !errors.Is(err, ErrInvalid) {
		t.Fatal("unknown preset accepted")
	}
}
