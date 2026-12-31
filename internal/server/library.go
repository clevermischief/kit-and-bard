package server

import (
	"context"
	"errors"
	"net/http"
	"time"

	"kitandbard/internal/library"
	"kitandbard/internal/yoto"
)

type LibrarySource interface {
	Current(context.Context) (library.Snapshot, error)
	Sync(context.Context) (library.Snapshot, error)
}

type LibraryView struct {
	EmbargoPolicy     *library.EmbargoPolicy    `json:"embargo_policy,omitempty"`
	Memberships       []library.GiftRef         `json:"memberships,omitempty"`
	Status            string                    `json:"status"`
	Cards             []yoto.LibraryCard        `json:"cards"`
	SyncedAt          int64                     `json:"synced_at"`
	QuarantineEnabled bool                      `json:"quarantine_enabled"`
	Quarantined       []library.QuarantinedCard `json:"quarantined"`
	Additions         []library.LibraryAddition `json:"additions"`
}

func (a *accountHandlers) libraryAccess(w http.ResponseWriter, r *http.Request) bool {
	status, err := a.opts.Vault.Inspect(r.Context())
	if err != nil {
		apiError(w, http.StatusServiceUnavailable, "library_unavailable")
		return false
	}
	if status != "ok" && status != "refreshing" {
		replyJSON(w, http.StatusOK, LibraryView{Status: status, Cards: []yoto.LibraryCard{}})
		return false
	}
	if a.opts.Library == nil {
		apiError(w, http.StatusServiceUnavailable, "library_unavailable")
		return false
	}
	return true
}

func (a *accountHandlers) listLibrary(w http.ResponseWriter, r *http.Request) {
	if !a.libraryAccess(w, r) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	snapshot, err := a.opts.Library.Current(ctx)
	if err != nil {
		libraryError(w, err)
		return
	}
	replyCompressedJSON(w, r, http.StatusOK, a.libraryView(ctx, snapshot))
}

func (a *accountHandlers) syncLibrary(w http.ResponseWriter, r *http.Request) {
	var input struct{}
	if !readJSON(w, r, &input) || !a.libraryAccess(w, r) {
		return
	}
	// Known-read retry budget is 45 seconds; bound just this route accordingly.
	if err := http.NewResponseController(w).SetWriteDeadline(a.opts.Now().Add(55 * time.Second)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		apiError(w, http.StatusServiceUnavailable, "library_unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 50*time.Second)
	defer cancel()
	snapshot, err := a.opts.Library.Sync(ctx)
	if err != nil {
		libraryError(w, err)
		return
	}
	if !a.libraryAccess(w, r) {
		return
	}
	replyCompressedJSON(w, r, http.StatusOK, a.libraryView(ctx, snapshot))
}

func libraryError(w http.ResponseWriter, err error) {
	status := http.StatusServiceUnavailable
	if errors.Is(err, library.ErrBusy) {
		status = http.StatusConflict
	}
	if errors.Is(err, library.ErrCooldown) || errors.Is(err, yoto.ErrRateLimited) {
		w.Header().Set("Retry-After", "60")
		status = http.StatusTooManyRequests
	}
	apiError(w, status, "library_sync_unavailable")
}
