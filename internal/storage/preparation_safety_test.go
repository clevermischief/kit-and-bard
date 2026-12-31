package storage

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/storage/accountdb"
	"kitandbard/internal/storage/cutoverdb"
	"kitandbard/internal/storage/foundationdb"
	"kitandbard/internal/storage/playersdb"
	"kitandbard/internal/vault"
	"kitandbard/internal/yoto"
)

func TestPreparationCopiesEmptyHouseholdWithoutInventingFeatureState(t *testing.T) {
	t.Parallel()
	snapshot, staging := frozenPreparationFixture(t)
	report, err := PrepareOwnerStores(t.Context(), snapshot, staging)
	if err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"users", "sessions", "library_cards", "card_usage", "listening_history", "battery_context"} {
		assertPreparationRows(t, report, table, 0)
	}
	for _, table := range []string{"library_state", "player_collection", "battery_settings"} {
		assertPreparationRows(t, report, table, 1)
	}
	assertPreparationRows(t, report, "yoto_accounts", 2) // Players and Studio grants
	if _, err := PrepareOwnerStores(t.Context(), snapshot, staging); err != nil {
		t.Fatal("empty prepared stores failed verification", err)
	}
}

func TestPreparedPlayersKeepRetentionAndContextExpiryAtomic(t *testing.T) {
	t.Parallel()
	snapshot, staging := preparationFixture(t)
	if _, err := PrepareOwnerStores(t.Context(), snapshot, staging); err != nil {
		t.Fatal(err)
	}
	db, err := openDatabase(t.Context(), filepath.Join(staging, "players.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.close(context.Background()) })
	// Exercise the existing privacy transaction against only the Players schema.
	store := &Store{tenant: db}
	if err := store.ApplyHistoryRetention(t.Context(), 1, 1, time.UnixMilli(1800172800000)); err != nil {
		t.Fatal(err)
	}
	rows, err := playersdb.New(db.read).ReadBatteryContext(t.Context(), playersdb.ReadBatteryContextParams{AfterKey: `["","",-9223372036854775808]`, FirstPage: 1})
	if err != nil || len(rows) != 0 {
		t.Fatal("shortened retention kept expired listening context")
	}
	if days, err := store.HistoryRetention(t.Context()); err != nil || days != 1 {
		t.Fatal("retention policy did not commit with context expiry")
	}
}

type preparationRefresher struct{ calls int }

func (r *preparationRefresher) Refresh(context.Context, time.Time, string) (yoto.Token, error) {
	r.calls++
	return yoto.Token{}, errors.New("unexpected refresh")
}

func TestPreparedPendingVaultRequiresSignInWithoutRefresh(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	source := openTestStore(t, filepath.Join(root, "source"))
	refresh := &preparationRefresher{}
	opts := vault.Options{Repository: source, OAuth: refresh, Key: bytes.Repeat([]byte{7}, 32),
		Random: rand.Reader, ClientID: "client", Redirect: "https://example.test/yoto/callback"}
	grant, err := vault.New(t.Context(), opts)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1800000000, 0)
	if err := grant.Put(t.Context(), now, yoto.Token{AccessToken: "access-secret", RefreshToken: "refresh-secret", Expiry: now.Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if err := source.BeginRefresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	snapshot := filepath.Join(root, "frozen.db")
	if _, err := source.tenant.write.ExecContext(t.Context(), mustSQL("sql/backup.sql"), snapshot); err != nil {
		t.Fatal(err)
	}
	staging := filepath.Join(root, "prepared")
	if _, err := PrepareOwnerStores(t.Context(), snapshot, staging); err != nil {
		t.Fatal(err)
	}
	assertPreparedVaultRecovery(t, staging, opts, refresh)
}

func assertPreparedVaultRecovery(t *testing.T, staging string, opts vault.Options, refresh *preparationRefresher) {
	t.Helper()
	db, err := openDatabase(t.Context(), filepath.Join(staging, "account.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.close(context.Background()) })
	opts.Repository = &Store{tenant: db}
	grant, err := vault.New(t.Context(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if status, err := grant.Status(t.Context()); err != nil || status != "needs_sign_in" || refresh.calls != 0 {
		t.Fatal("copied pending refresh was replayed or accepted")
	}
	if _, err := grant.Access(t.Context(), time.Unix(1800000000, 0)); err == nil || refresh.calls != 0 {
		t.Fatal("uncertain credential reached upstream")
	}
}

func TestPreparationCredentialsAndPrivateEvidenceAreRedacted(t *testing.T) {
	t.Parallel()
	var output bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&output, nil))
	for _, value := range []any{
		copyRecord{raw: "private-record"}, Preparation{SourceSHA256: "private-source-digest"},
		accountdb.YotoAccount{RefreshCipher: []byte("private-cipher")},
		cutoverdb.ReadYotoAccountsRow{Record: "private-account"},
		foundationdb.ReadUsersRow{Record: "private-password"},
	} {
		logger.Info("private evidence", "value", value)
	}
	if strings.Contains(output.String(), "private-") || strings.Count(output.String(), "[REDACTED]") != 5 {
		t.Fatal("preparation evidence or credential rows leaked to logs")
	}
}
