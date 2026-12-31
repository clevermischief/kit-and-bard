package reqid

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"testing"
)

func logged(t *testing.T, ctx context.Context, level slog.Level) map[string]any {
	t.Helper()
	var buf bytes.Buffer
	logger := slog.New(NewHandler(slog.NewJSONHandler(&buf, nil))).With("version", "test")
	logger.Log(ctx, level, "storage read failed", "store", "players")
	if buf.Len() == 0 {
		return nil
	}
	var entry map[string]any
	if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
		t.Fatal(err)
	}
	if entry["store"] != "players" || entry["version"] != "test" {
		t.Fatalf("entry lost its own fields: %v", entry)
	}
	return entry
}

func TestHandlerAddsTheRequest(t *testing.T) {
	t.Parallel()
	ctx := With(t.Context(), "0123456789abcdef")
	if got := From(ctx); got != "0123456789abcdef" {
		t.Fatalf("From = %q", got)
	}
	if got := From(With(t.Context(), "")); got != "" {
		t.Fatalf("empty id stored %q", got)
	}
	entry := logged(t, ctx, slog.LevelWarn)
	if entry["request_id"] != "0123456789abcdef" || entry["job_id"] != nil {
		t.Fatalf("request entry = %v", entry)
	}
	if logged(t, ctx, slog.LevelDebug) != nil {
		t.Fatal("handler ignored the inner level")
	}
}

func TestHandlerAddsOneIDPerRoundOfWork(t *testing.T) {
	t.Parallel()
	first, second := Job(t.Context(), "history"), Job(t.Context(), "history")
	a, again, b := logged(t, first, slog.LevelWarn), logged(t, first, slog.LevelWarn), logged(t, second, slog.LevelWarn)
	if a["job"] != "history" || a["job_id"] != again["job_id"] || len(a["job_id"].(string)) != 16 {
		t.Fatalf("one round = %v then %v", a, again)
	}
	if a["job_id"] == b["job_id"] {
		t.Fatal("two rounds shared an id")
	}
	plain := logged(t, t.Context(), slog.LevelWarn)
	if plain["job"] != nil || plain["request_id"] != nil {
		t.Fatalf("entry outside any work = %v", plain)
	}
}
