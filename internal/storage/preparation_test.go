package storage

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"kitandbard/internal/storage/accountdb"
	"kitandbard/internal/storage/cutoverdb"
	"kitandbard/internal/storage/librarydb"
	"kitandbard/internal/storage/playersdb"
)

func preparationFixture(t *testing.T) (string, string) {
	t.Helper()
	return frozenPreparationFixture(t, "instance_export.sql", "separation_details.sql")
}

func frozenPreparationFixture(t *testing.T, fixtures ...string) (string, string) {
	t.Helper()
	root := t.TempDir()
	s := openTestStore(t, filepath.Join(root, "source"))
	for _, fixture := range fixtures {
		if _, err := s.tenant.write.ExecContext(t.Context(), testSQL(t, fixture)); err != nil {
			t.Fatal(err)
		}
	}
	snapshot := filepath.Join(root, "frozen.db")
	if _, err := s.tenant.write.ExecContext(t.Context(), mustSQL("sql/backup.sql"), snapshot); err != nil {
		t.Fatal(err)
	}
	return snapshot, filepath.Join(root, "prepared")
}

func TestPreparationSeparatesOwnersAndPreservesFrozenRecords(t *testing.T) {
	t.Parallel()
	snapshot, staging := preparationFixture(t)
	before, err := fingerprintSnapshot(t.Context(), snapshot)
	if err != nil {
		t.Fatal(err)
	}
	report, err := PrepareOwnerStores(t.Context(), snapshot, staging)
	if err != nil {
		t.Fatal(err)
	}
	if report.State != "prepared" || report.QuarantinedSettings != 1 || len(report.Owners) != 4 {
		t.Fatal("incomplete preparation evidence")
	}
	if err := matchPreparationSource(t.Context(), snapshot, before); err != nil {
		t.Fatal("preparation modified its frozen source")
	}
	assertPreparedPrivateOwners(t, staging)
	repeated, err := PrepareOwnerStores(t.Context(), snapshot, staging)
	if err != nil || !reflect.DeepEqual(report, repeated) {
		t.Fatal("verified preparation did not reopen read-only with identical evidence", err)
	}
	if _, err := os.Stat(filepath.Join(staging, "studio.db")); !os.IsNotExist(err) {
		t.Fatal("preparation invented a Studio store")
	}
	assertPreparationRows(t, report, "listening_history", 516)
	assertPreparationRows(t, report, "battery_log", 259)
	assertPreparationRows(t, report, "card_usage", 1)
	assertPreparationRows(t, report, "routines", 1)
	assertPreparationRows(t, report, "routine_players", 1)
	assertPreparationRows(t, report, "listener_profiles", 3)
	assertPreparationRows(t, report, "listener_favourites", 3)
	assertPreparationRows(t, report, "card_ratings", 3)
	assertPreparationRows(t, report, "history_listeners", 2)
	assertPreparationRows(t, report, "history_listener_links", 1)
	assertPreparationRows(t, report, "api_keys", 2)
	assertPreparationRows(t, report, "api_key_players", 4)
	assertPreparationRows(t, report, "api_key_cards", 4)
	assertPreparationRows(t, report, "command_log", 2)
	assertPreparationRows(t, report, "listening_days", 2)
	assertPreparationRows(t, report, "listening_finishes", 3)
}

func assertPreparedPrivateOwners(t *testing.T, staging string) {
	t.Helper()
	account := preparedReader(t, staging, "account")
	rows, err := accountdb.New(account).ReadYotoAccounts(t.Context(), accountdb.ReadYotoAccountsParams{AfterKey: `[-9223372036854775808]`, FirstPage: 1})
	if err != nil || len(rows) != 2 || !strings.Contains(rows[0].Record, `"refresh_in_progress":1`) || !strings.Contains(rows[0].Record, `"refresh_cipher":"1111"`) {
		t.Fatal("copy changed vault ciphertext or pending marker")
	}
	library := preparedReader(t, staging, "library")
	assertPreparedPhoto(t, librarydb.New(library))
	details, err := librarydb.New(library).ReadCardDetails(t.Context(), librarydb.ReadCardDetailsParams{AfterKey: `[""]`, FirstPage: 1})
	if err != nil || len(details) != 1 || strings.Contains(details[0].Record, "played_at") || strings.Contains(details[0].Record, "discard-private") {
		t.Fatal("shared metadata retained listening dates or unknown JSON")
	}
	players := playersdb.New(preparedReader(t, staging, "players"))
	channels, err := players.ReadNotifyChannels(t.Context(), playersdb.ReadNotifyChannelsParams{AfterKey: `[-9223372036854775808]`, FirstPage: 1})
	if err != nil || len(channels) != 1 || !strings.Contains(channels[0].Record, `"secret":"00FF10AB7F"`) || !strings.Contains(channels[0].Record, `"revision":3`) {
		t.Fatal("copy changed a sealed notification channel")
	}
	assertPreparedRoutineRun(t, players)
	assertPreparedBatteryConditions(t, players)
	settings, err := players.ReadSettings(t.Context(), playersdb.ReadSettingsParams{AfterKey: `["",""]`, FirstPage: 1})
	if err != nil || len(settings) != 2 {
		t.Fatal("known Players settings were lost or unknown settings leaked")
	}
}

func assertPreparedPhoto(t *testing.T, library *librarydb.Queries) {
	t.Helper()
	photo, err := library.CardPhotoBytes(t.Context(), strings.Repeat("a", 64))
	if err != nil || !bytes.Equal(photo, []byte{0, 255, 1}) {
		t.Fatal("cutover lost private card photo", err)
	}
}

func assertPreparedBatteryConditions(t *testing.T, players *playersdb.Queries) {
	t.Helper()
	readings, err := players.ReadBatteryLog(t.Context(), playersdb.ReadBatteryLogParams{AfterKey: `["visible","",0]`, FirstPage: 1})
	if err != nil || len(readings) == 0 || !strings.Contains(readings[0].Record, `"nightlight":1`) || !strings.Contains(readings[0].Record, `"day_bright":40`) {
		t.Fatal("copy lost the battery reading conditions", err)
	}
}

func assertPreparedRoutineRun(t *testing.T, players *playersdb.Queries) {
	t.Helper()
	runs, err := players.ReadRoutineRuns(t.Context(), playersdb.ReadRoutineRunsParams{AfterKey: `[-9223372036854775808]`, FirstPage: 1})
	if err != nil || len(runs) != 1 || !strings.Contains(runs[0].Record, `"slot":"2026-10-30 19:30"`) || !strings.Contains(runs[0].Record, `"ended_at":null`) {
		t.Fatal("copy changed an active routine run")
	}
}

func preparedReader(t *testing.T, root, owner string) cutoverdb.DBTX {
	t.Helper()
	db, err := openImmutableDatabase(t.Context(), filepath.Join(root, owner+".db"), declaredSchema(owner))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func assertPreparationRows(t *testing.T, report Preparation, table string, rows int64) {
	t.Helper()
	for _, owner := range report.Owners {
		for _, item := range owner.Tables {
			if item.Table == table {
				if item.Rows != rows {
					t.Fatalf("%s rows = %d; want %d", table, item.Rows, rows)
				}
				return
			}
		}
	}
	t.Fatalf("missing table evidence for %s", table)
}

func TestPreparationInterruptedOwnerCopiesRestartFromFrozenSource(t *testing.T) {
	t.Parallel()
	for _, stopAfter := range []string{"foundation", "account", "library", "players"} {
		t.Run(stopAfter, func(t *testing.T) {
			snapshot, staging := preparationFixture(t)
			assertInterruptedPreparationResumes(t, snapshot, staging, stopAfter)
		})
	}
}

func assertInterruptedPreparationResumes(t *testing.T, snapshot, staging, stopAfter string) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	_, err := prepareOwnerStores(ctx, snapshot, staging, func(owner string) error {
		if owner == stopAfter {
			cancel()
			return ctx.Err()
		}
		return nil
	})
	if err == nil {
		t.Fatal("interruption accepted as a complete preparation")
	}
	raw, err := os.ReadFile(filepath.Join(staging, "preparation.json"))
	if err != nil {
		t.Fatal(err)
	}
	var interrupted Preparation
	if json.Unmarshal(raw, &interrupted) != nil || interrupted.State != "copying" {
		t.Fatal("incomplete owner set was marked prepared")
	}
	if _, err := PrepareOwnerStores(t.Context(), snapshot, staging); err != nil {
		t.Fatal("interrupted copy did not resume", err)
	}
}
