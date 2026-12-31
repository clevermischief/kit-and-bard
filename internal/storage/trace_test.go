package storage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"kitandbard/internal/reqid"
)

func tracedStore(t *testing.T) (*Store, func() []map[string]any) {
	t.Helper()
	s := openTestStore(t, t.TempDir())
	var logs bytes.Buffer
	s.SetLogger(slog.New(reqid.NewHandler(slog.NewJSONHandler(&logs, nil))))
	return s, func() []map[string]any {
		t.Helper()
		var entries []map[string]any
		for line := range strings.Lines(logs.String()) {
			var entry map[string]any
			if err := json.Unmarshal([]byte(line), &entry); err != nil {
				t.Fatal(err)
			}
			entries = append(entries, entry)
		}
		logs.Reset()
		return entries
	}
}

// misplaceHistory makes every later statement on listening_history fail.
func misplaceHistory(t *testing.T, s *Store) {
	t.Helper()
	if _, err := s.tenant.write.ExecContext(t.Context(), "ALTER TABLE listening_history RENAME TO misplaced"); err != nil {
		t.Fatal(err)
	}
}

func TestFailedQueryNamesItsRequest(t *testing.T) {
	t.Parallel()
	s, logged := tracedStore(t)
	if _, err := s.HistoryRetention(t.Context()); err != nil || len(logged()) != 0 {
		t.Fatal("a working read was logged as a failure", err)
	}
	misplaceHistory(t, s)
	request := reqid.With(t.Context(), "0123456789abcdef")
	if _, err := s.tenant.read.QueryContext(request, "-- name: ReadPlays :many\nSELECT id FROM listening_history"); err == nil { //nolint:sqlclosecheck // The query must fail, so there are no rows to close.
		t.Fatal("the missing table was read")
	}
	entries := logged()
	if len(entries) != 1 {
		t.Fatalf("one failure made %d entries: %v", len(entries), entries)
	}
	if got := entries[0]; got["op"] != "ReadPlays" || got["store"] != "default" || got["request_id"] != "0123456789abcdef" ||
		!strings.Contains(got["error"].(string), "listening_history") {
		t.Fatalf("request failure = %v", got)
	}
}

func TestFailedTransactionNamesItsJob(t *testing.T) {
	t.Parallel()
	s, logged := tracedStore(t)
	misplaceHistory(t, s)
	job := reqid.Job(t.Context(), "history")
	tx, err := s.tenant.write.BeginTx(job, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(job, "DELETE FROM listening_history"); err == nil {
		t.Fatal("the missing table was changed")
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	entries := logged()
	if len(entries) != 1 || entries[0]["op"] != "query" || entries[0]["job"] != "history" || entries[0]["job_id"] == nil {
		t.Fatalf("job failure = %v", entries)
	}
}

func TestExpectedStorageAnswersAreNotLoggedAsFailures(t *testing.T) {
	t.Parallel()
	s, logged := tracedStore(t)
	if _, err := s.tenant.write.ExecContext(t.Context(), "CREATE TEMP TABLE once (id INTEGER PRIMARY KEY)"); err != nil {
		t.Fatal(err)
	}
	for want := range 2 {
		_, err := s.tenant.write.ExecContext(t.Context(), "INSERT INTO once (id) VALUES (1)")
		if (err != nil) != (want == 1) {
			t.Fatal("unexpected constraint answer", err)
		}
	}
	gone, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := s.HistoryRetention(gone); err == nil {
		t.Fatal("a canceled read succeeded")
	}
	if entries := logged(); len(entries) != 0 {
		t.Fatalf("expected answers were logged: %v", entries)
	}
}

func TestRetriedBackgroundFailuresAreLoggedOnceAMinute(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var logs bytes.Buffer
		f := newFailureLog("players.db")
		f.logger.Store(slog.New(slog.NewJSONHandler(&logs, nil)))
		count := func(ctx context.Context, op string) int {
			logs.Reset()
			f.record(ctx, op, errors.New("database is locked"))
			return strings.Count(logs.String(), "storage operation failed")
		}
		first, retry, other := count(t.Context(), "SaveHistory"), count(t.Context(), "SaveHistory"), count(t.Context(), "SaveBattery")
		if first != 1 || retry != 0 || other != 1 {
			t.Fatalf("background entries = %d, %d, %d", first, retry, other)
		}
		if count(reqid.With(t.Context(), "0123456789abcdef"), "SaveHistory") != 1 {
			t.Fatal("a request failure was held back")
		}
		time.Sleep(time.Minute) // Fake time.
		if count(t.Context(), "SaveHistory") != 1 {
			t.Fatal("a lasting failure went quiet")
		}
	})
}
