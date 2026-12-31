package storage

import (
	"errors"
	"kitandbard/internal/commandlog"
	"slices"
	"strings"
	"testing"

	"kitandbard/internal/apikey"
)

func TestJukeboxesRoundTripRotateAndCascade(t *testing.T) {
	t.Parallel()
	s := openTestStore(t, t.TempDir())
	ctx := t.Context()
	hash := strings.Repeat("a", 64)
	in := apikey.Key{Name: "Kitchen", Players: []string{"p1"}, Cards: []string{"c2", "c1"}, Permissions: []string{"play", "volume"},
		Preset: apikey.PresetAutomation, ExpiresAt: 9_000_000,
		Schedule: []apikey.Opening{{Days: 31, From: 420, To: 1140}}, Origins: []string{"http://dash.lan:8123"}, People: apikey.PeopleChosen,
		PeopleIDs: []int64{2, 5}, Theme: "dim", CreatedAt: 1000}
	saved, err := s.CreateKey(ctx, in, apikey.StoredSecret{Hash: hash, Sealed: "sealed-1"})
	if err != nil || saved.ID == 0 || saved.Revision != 1 || saved.SecretSealed != "sealed-1" {
		t.Fatal(saved, err)
	}
	got, err := s.KeyBySecret(ctx, hash)
	if err != nil || got.Name != "Kitchen" || !slices.Equal(got.Cards, []string{"c2", "c1"}) || len(got.Schedule) != 1 || got.Origins[0] != "http://dash.lan:8123" {
		t.Fatal("card order or fields lost", got, err)
	}
	assertJukeboxBrowsing(t, got)
	got = assertJukeboxUpdateAndRotate(t, s, got, hash)
	assertJukeboxTouch(t, s, got.ID)
	if err := s.DeleteKey(ctx, got.ID); err != nil {
		t.Fatal(err)
	}
	if list, err := s.Keys(ctx); err != nil || len(list) != 0 {
		t.Fatal(list, err)
	}
}

func assertJukeboxUpdateAndRotate(t *testing.T, s *Store, got apikey.Key, hash string) apikey.Key {
	t.Helper()
	ctx := t.Context()
	got.AllCards, got.Cards, got.Paused = true, []string{}, true
	got, err := s.UpdateKey(ctx, got)
	if err != nil || got.Revision != 2 || !got.AllCards || len(got.Cards) != 0 || !got.Paused {
		t.Fatal(got, err)
	}
	if _, err := s.UpdateKey(ctx, apikey.Key{ID: got.ID, Name: "x", Revision: 1}); !errors.Is(err, apikey.ErrConflict) {
		t.Fatal("stale revision saved", err)
	}
	if rotated, err := s.RotateKey(ctx, got.ID, apikey.StoredSecret{Hash: strings.Repeat("b", 64), Sealed: "sealed-2"}); err != nil || rotated.SecretSealed != "sealed-2" {
		t.Fatal("a new key did not replace the sealed secret", rotated.SecretSealed, err)
	}
	if _, err := s.KeyBySecret(ctx, hash); !errors.Is(err, apikey.ErrNotFound) {
		t.Fatal("old secret still works", err)
	}
	if byID, err := s.KeyByID(ctx, got.ID); err != nil || byID.SecretHash != strings.Repeat("b", 64) {
		t.Fatal("KeyByID does not carry the current secret hash", byID.SecretHash, err)
	}
	if _, err := s.KeyByID(ctx, got.ID+100); !errors.Is(err, apikey.ErrNotFound) {
		t.Fatal(err)
	}
	return got
}

func assertJukeboxTouch(t *testing.T, s *Store, id int64) {
	t.Helper()
	ctx := t.Context()
	if err := s.TouchKey(ctx, id, 500_000, "192.168.1.20"); err != nil {
		t.Fatal(err)
	}
	if err := s.TouchKey(ctx, id, 510_000, "192.168.1.20"); err != nil {
		t.Fatal(err)
	}
	list, err := s.Keys(ctx)
	if err != nil || list[0].LastUsedAt != 500_000 || list[0].LastUsedIP != "192.168.1.20" || list[0].SecretSealed != "sealed-2" {
		t.Fatal("touched more than once a minute, or the address or sealed secret was not kept", list, err)
	}
	if err := s.TouchKey(ctx, id, 520_000, "192.168.1.21"); err != nil {
		t.Fatal(err)
	}
	if list, err = s.Keys(ctx); err != nil || list[0].LastUsedAt != 520_000 || list[0].LastUsedIP != "192.168.1.21" {
		t.Fatal("a new address was not noted at once", list, err)
	}
}

func TestCommandLogPagesFiltersAndPrunes(t *testing.T) {
	t.Parallel()
	s := openTestStore(t, t.TempDir())
	ctx := t.Context()
	level := int64(5)
	entries := []commandlog.CommandEntry{
		{At: 1000, PlayerID: "p1", PlayerName: "Bedroom", Action: "pause", Result: "sent", Source: commandlog.CommandSource{Kind: commandlog.KindWeb, Via: "player_controls"}},
		{At: 2000, PlayerID: "p2", PlayerName: "Kitchen", Action: "volume_set", Result: "sent", Detail: commandlog.CommandDetail{Level: &level},
			Source: commandlog.CommandSource{Kind: commandlog.KindKey, ID: 4, Name: "Speaker bridge", Via: "herald", ClientIP: "192.168.1.20"}},
		{At: 3000, PlayerID: "p1", PlayerName: "Bedroom", Action: "card_start", Result: "permission_missing", Detail: commandlog.CommandDetail{CardID: "abc12"},
			Source: commandlog.CommandSource{Kind: commandlog.KindKey, ID: 4, Name: "Speaker bridge", Via: "herald", ClientIP: "192.168.1.20"}},
	}
	for _, e := range entries {
		if err := s.AddCommand(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	assertCommandPages(t, s)
	if err := s.PruneCommands(ctx, 2500); err != nil {
		t.Fatal(err)
	}
	if left, _ := s.Commands(ctx, commandlog.Filter{Limit: 10}); len(left) != 1 || left[0].At != 3000 {
		t.Fatal("prune", left)
	}
}

func assertCommandPages(t *testing.T, s *Store) {
	t.Helper()
	ctx := t.Context()
	all, err := s.Commands(ctx, commandlog.Filter{Limit: 10})
	if err != nil || len(all) != 3 || all[0].At != 3000 || all[0].Detail.CardID != "abc12" {
		t.Fatal("newest first, detail kept", all, err)
	}
	if all[1].Detail.Level == nil || *all[1].Detail.Level != 5 || all[1].Source.ClientIP != "192.168.1.20" || all[1].Source.Name != "Speaker bridge" {
		t.Fatal("source or level lost", all[1])
	}
	if mine, _ := s.Commands(ctx, commandlog.Filter{Kind: commandlog.KindKey, SourceID: 4, Limit: 10}); len(mine) != 2 {
		t.Fatal("filter by key", mine)
	}
	if bedroom, _ := s.Commands(ctx, commandlog.Filter{PlayerID: "p1", Limit: 10}); len(bedroom) != 2 {
		t.Fatal("filter by player", bedroom)
	}
	if older, _ := s.Commands(ctx, commandlog.Filter{Before: all[0].ID, Limit: 10}); len(older) != 2 || older[0].At != 2000 {
		t.Fatal("paging back", older)
	}
}

// The people and look a parent chose come back as saved.
func assertJukeboxBrowsing(t *testing.T, got apikey.Key) {
	t.Helper()
	if got.Preset != apikey.PresetAutomation || got.ExpiresAt != 9_000_000 || !slices.Equal(got.Permissions, []string{"play", "volume"}) {
		t.Fatal("preset, expiry or permissions lost", got)
	}
	if got.People != apikey.PeopleChosen || !slices.Equal(got.PeopleIDs, []int64{2, 5}) || got.Theme != "dim" {
		t.Fatal("people or theme lost", got)
	}
}

func TestJukeboxLimit(t *testing.T) {
	t.Parallel()
	s := openTestStore(t, t.TempDir())
	ctx := t.Context()
	for i := range apikey.MaxKeys {
		hash := strings.Repeat(string(rune('a'+i%6)), 63) + string(rune('a'+i/6))
		if _, err := s.CreateKey(ctx, apikey.Key{Name: "j", Preset: apikey.PresetCustom, Permissions: []string{}, CreatedAt: 1}, apikey.StoredSecret{Hash: hash}); err != nil {
			t.Fatal(i, err)
		}
	}
	if _, err := s.CreateKey(ctx, apikey.Key{Name: "j", CreatedAt: 1}, apikey.StoredSecret{Hash: strings.Repeat("f", 64)}); !errors.Is(err, apikey.ErrTooMany) {
		t.Fatal(err)
	}
}
