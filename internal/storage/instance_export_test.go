package storage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/history"
	"kitandbard/internal/instanceexport"
	"kitandbard/internal/library"
	"kitandbard/internal/players"
)

func exportFixture(t *testing.T) *Store {
	t.Helper()
	store := openTestStore(t, t.TempDir())
	if _, err := store.tenant.write.ExecContext(t.Context(), testSQL(t, "instance_export.sql")); err != nil {
		t.Fatal(err)
	}
	return store
}

func allExportSections() []string {
	var ids []string
	for _, section := range instanceexport.Catalog().Sections {
		ids = append(ids, section.ID)
	}
	return ids
}

func exportClock() time.Time { return time.Unix(1800000000, 0) }

func TestInstanceExportPrivacySectionsAndManifestRoundTrip(t *testing.T) {
	t.Parallel()
	store := exportFixture(t)
	service := instanceexport.New(store, exportClock, "test-version")
	raw, err := service.Export(t.Context(), instanceexport.Selection{Scope: "combined", Sections: allExportSections()})
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"battery-private-context", "hidden-private", "inactive-private", "private-last-card", "provider-private", "removed-private", "disabled-private", "setting-private", "account-private", "password-private", "session-private", "cover_url", "played_at", "refresh_cipher", "jukebox-secret-hash", "jukebox-activity-private", "last_used_at"} {
		if bytes.Contains(raw, []byte(secret)) {
			t.Fatal("private field exported", secret)
		}
	}
	var bundle instanceexport.Bundle
	if err := json.Unmarshal(raw, &bundle); err != nil {
		t.Fatal(err)
	}
	if bundle.Manifest.AppVersion != "test-version" || bundle.Manifest.Household != "default" || len(bundle.Sections) != 15 {
		t.Fatal(bundle.Manifest)
	}
	assertExportManifest(t, bundle)
	assertExportReferences(t, bundle)
}

func assertExportManifest(t *testing.T, bundle instanceexport.Bundle) {
	t.Helper()
	counts := map[string]int{"players.remember_settings": 2, "players.battery_settings": 1, "players.battery": 1, "players.settings": 1, "players.diagnostics": 1, "players.preferences": 1, "shared.card_preferences": 2, "shared.library": 2, "players.history": 1, "players.bookmarks": 1, "players.listeners": 2, "players.card_ratings": 1, "players.api_keys": 1, "players.listening_days": 1, "players.listening_finishes": 2}
	for _, section := range bundle.Manifest.Sections {
		data := bundle.Sections[section.ID]
		sum := sha256.Sum256(data)
		if section.Rows != counts[section.ID] || section.SHA256 != hex.EncodeToString(sum[:]) || section.Bytes != len(data) {
			t.Fatal(section)
		}
	}
}

func assertExportReferences(t *testing.T, bundle instanceexport.Bundle) {
	t.Helper()
	var preferences []struct {
		Notes          string `json:"notes"`
		VersionGroup   string `json:"version_group"`
		SeriesPosition *int   `json:"series_position"`
	}
	if err := json.Unmarshal(bundle.Sections["shared.card_preferences"], &preferences); err != nil {
		t.Fatal(err)
	}
	if preferences[0].Notes != "A note <&> \"quote\"" || preferences[0].VersionGroup != preferences[1].VersionGroup || *preferences[0].SeriesPosition != 2 {
		t.Fatal(preferences)
	}
	assertSeparatedRememberSettings(t, bundle)
	// A logical encode/decode cycle preserves references and checksums. This is
	// format compatibility evidence, not an implemented database restore workflow.
	var encoded bytes.Buffer
	encoder := json.NewEncoder(&encoded)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(bundle); err != nil {
		t.Fatal(err)
	}
	var roundtrip instanceexport.Bundle
	if err := json.Unmarshal(encoded.Bytes(), &roundtrip); err != nil {
		t.Fatal(err)
	}
	var original, restored any
	if err := json.Unmarshal(bundle.Sections["players.history"], &original); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(roundtrip.Sections["players.history"], &restored); err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(original) != fmt.Sprint(restored) {
		t.Fatal("round-trip lost logical records")
	}
	for id, data := range bundle.Sections {
		if !bytes.Equal(data, roundtrip.Sections[id]) {
			t.Fatal("round-trip changed checksum bytes", id)
		}
	}
}

func TestInstanceExportPinsOneSnapshotAcrossConcurrentWrites(t *testing.T) {
	t.Parallel()
	store := exportFixture(t)
	calls := 0
	now := func() time.Time {
		calls++
		if calls == 1 {
			// The anchor read already pinned the transaction. A concurrent writer
			// changes visibility and notes before either section query executes.
			if _, err := store.PutPlayerPreferences(t.Context(), players.Change{Revision: 0, Players: []players.Preference{{ID: "visible", Hidden: true}, {ID: "hidden-private", Hidden: true}}}); err != nil {
				t.Fatal(err)
			}
			if _, err := store.SaveAnnotation(t.Context(), library.Annotation{CardID: "CardA", Revision: 1, Notes: "Changed after snapshot", Visibility: "archived"}); err != nil {
				t.Fatal(err)
			}
		}
		return exportClock()
	}
	snapshot, err := store.ExportSnapshot(t.Context(), []string{"players.preferences", "players.history", "shared.card_preferences"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(snapshot.Sections["players.preferences"], []byte("visible")) || !bytes.Contains(snapshot.Sections["players.history"], []byte("visible-history")) || bytes.Contains(snapshot.Sections["shared.card_preferences"], []byte("Changed after snapshot")) {
		t.Fatal("mixed snapshot")
	}
	latest, err := store.ExportSnapshot(t.Context(), []string{"players.history"}, exportClock)
	if err != nil || string(latest.Sections["players.history"]) != "[]" {
		t.Fatal(latest, err)
	}
}

func TestInstanceExportPagesAndHonorsCancellationAndBounds(t *testing.T) {
	t.Parallel()
	store := exportFixture(t)
	entries := make([]history.Entry, 600)
	for i := range entries {
		entries[i] = history.Entry{ID: fmt.Sprintf("page-%04d", i), PlayerID: "visible", StartedAt: 1000, EndedAt: 2000}
	}
	if err := store.SaveHistory(t.Context(), entries, 0); err != nil {
		t.Fatal(err)
	}
	snapshot, err := store.ExportSnapshot(t.Context(), []string{"players.history"}, exportClock)
	if err != nil {
		t.Fatal(err)
	}
	var rows []json.RawMessage
	if err := json.Unmarshal(snapshot.Sections["players.history"], &rows); err != nil || len(rows) != 601 {
		t.Fatal(len(rows), err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := store.ExportSnapshot(ctx, []string{"players.history"}, exportClock); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := store.ExportSnapshot(t.Context(), []string{"unknown-secret"}, exportClock); !errors.Is(err, instanceexport.ErrSelection) {
		t.Fatal(err)
	}
	entries[0].TrackTitle = strings.Repeat("x", 33000)
	if err := store.SaveHistory(t.Context(), entries[:1], 0); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ExportSnapshot(t.Context(), []string{"players.history"}, exportClock); !errors.Is(err, instanceexport.ErrTooLarge) {
		t.Fatal(err)
	}
}

func assertSeparatedRememberSettings(t *testing.T, bundle instanceexport.Bundle) {
	t.Helper()
	var remember []instanceexport.RememberSettingRecord
	if err := json.Unmarshal(bundle.Sections["players.remember_settings"], &remember); err != nil || len(remember) != 2 || !remember[0].RememberPosition || remember[1].RememberPosition {
		t.Fatal("Remember settings lost during ownership split", err)
	}
	if bytes.Contains(bundle.Sections["shared.card_preferences"], []byte("remember_position")) {
		t.Fatal("shared preferences retained Players state")
	}
}

func TestListenerExportsKeepVisiblePlayersAndRatedCards(t *testing.T) {
	t.Parallel()
	store := exportFixture(t)
	snapshot, err := store.ExportSnapshot(t.Context(), []string{"players.listeners", "players.card_ratings"}, exportClock)
	if err != nil {
		t.Fatal(err)
	}
	var profiles []instanceexport.ListenerRecord
	if err := json.Unmarshal(snapshot.Sections["players.listeners"], &profiles); err != nil {
		t.Fatal(err)
	}
	if len(profiles) != 2 || profiles[0].ID != "0000000000000000002" || profiles[0].Name != "Ada" || len(profiles[0].Players) != 1 ||
		profiles[0].Players[0] != "visible" || len(profiles[0].Favourites) != 2 || profiles[0].Favourites[0] != "CardA" ||
		profiles[1].Name != "Bo" || len(profiles[1].Players) != 0 || len(profiles[1].Favourites) != 0 {
		t.Fatalf("listeners %s", snapshot.Sections["players.listeners"])
	}
	assertExportedRatings(t, snapshot)
}

func assertExportedRatings(t *testing.T, snapshot instanceexport.Snapshot) {
	t.Helper()
	var ratings []instanceexport.CardRatingRecord
	if err := json.Unmarshal(snapshot.Sections["players.card_ratings"], &ratings); err != nil || len(ratings) != 1 || ratings[0] != (instanceexport.CardRatingRecord{CardID: "CardA", Stars: 5}) {
		t.Fatalf("ratings %s %v", snapshot.Sections["players.card_ratings"], err)
	}
}

func TestJukeboxExportKeepsScopeWithoutKeyOrActivity(t *testing.T) {
	t.Parallel()
	store := exportFixture(t)
	snapshot, err := store.ExportSnapshot(t.Context(), []string{"players.api_keys"}, exportClock)
	if err != nil {
		t.Fatal(err)
	}
	raw := snapshot.Sections["players.api_keys"]
	var keys []instanceexport.KeyRecord
	if err := json.Unmarshal(raw, &keys); err != nil || len(keys) != 1 {
		t.Fatalf("keys %s %v", raw, err)
	}
	j := keys[0]
	if j.Name != "Kitchen" || j.AllPlayers || j.AllCards || !j.Paused || len(j.Schedule) != 1 ||
		!slices.Equal(j.Players, []string{"visible"}) || !slices.Equal(j.Cards, []string{"CardB", "CardA"}) ||
		!slices.Equal(j.Permissions, []string{"play", "volume"}) || !slices.Equal(j.Origins, []string{"http://dash.lan:8123"}) {
		t.Fatalf("jukebox %s", raw)
	}
	if j.Preset != "jukebox" {
		t.Fatal("preset lost", j.Preset)
	}
	assertExportLeavesOut(t, raw, "secret", "jukebox-activity-private", "last_used", "192.168.1.20", "hidden-private", "inactive-private")
}

func assertExportLeavesOut(t *testing.T, raw []byte, private ...string) {
	t.Helper()
	for _, value := range private {
		if bytes.Contains(raw, []byte(value)) {
			t.Fatal("jukebox export carries", value)
		}
	}
}
