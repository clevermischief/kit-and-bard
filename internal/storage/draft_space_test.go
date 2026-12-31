package storage

import (
	"errors"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/builder"
	"kitandbard/internal/modules"
	"kitandbard/internal/studio"
)

func TestFullDatabasePreservesDraft(t *testing.T) {
	t.Parallel()
	ctx, now := t.Context(), time.Unix(1800000000, 0)
	store := openStudioRuntime(t, t.TempDir(), modules.Studio).Studio
	d, err := store.CreateDraft(ctx, now, studio.Body{Draft: builder.Draft{Title: "First"}})
	if err != nil {
		t.Fatal(err)
	}
	// Cap growth at the current page count. The large body needs more pages.
	if _, err = store.tenant.write.ExecContext(ctx, testSQL(t, "limit-pages.sql")); err != nil {
		t.Fatal(err)
	}
	original := d.Revision
	d.Body.Description = strings.Repeat("x", 180000)
	if _, err = store.UpdateDraft(ctx, now, d); !errors.Is(err, studio.ErrDraftFull) {
		t.Errorf("want full on update, got %v", err)
	}
	if _, err = store.CreateDraft(ctx, now, d.Body); !errors.Is(err, studio.ErrDraftFull) {
		t.Errorf("want full on create, got %v", err)
	}
	saved, err := store.Draft(ctx, d.ID)
	if err != nil || saved.Revision != original || saved.Body.Title != "First" || saved.Body.Description != "" {
		t.Fatal("original changed", err)
	}
	if _, err = store.UpdateDraft(ctx, now, saved); err != nil {
		t.Fatal("small retry failed", err)
	}
}
