package server

import (
	"context"
	"errors"
	"net/http"
	"time"

	"kitandbard/internal/bookmarks"
)

type BookmarkSource interface {
	Bookmark(context.Context, string) (bookmarks.View, error)
	SetBookmark(context.Context, bookmarks.Change) (bookmarks.View, error)
	BookmarkPoints(context.Context) ([]bookmarks.Point, error)
}

type BookmarkSettingRequest struct {
	Enabled  *bool  `json:"enabled"`
	Revision *int64 `json:"revision"`
}

func (a *accountHandlers) bookmarkAccess(w http.ResponseWriter, r *http.Request) bool {
	if !a.libraryAccess(w, r) {
		return false
	}
	if a.opts.Bookmarks == nil {
		apiError(w, 503, "bookmarks_unavailable")
		return false
	}
	snapshot, err := a.opts.Library.Current(r.Context())
	if err != nil {
		bookmarkError(w, err)
		return false
	}
	for _, c := range snapshot.Cards {
		if c.ID == r.PathValue("id") {
			return true
		}
	}
	apiError(w, 404, "card_not_available")
	return false
}

func (a *accountHandlers) cardBookmark(w http.ResponseWriter, r *http.Request) {
	if !a.bookmarkAccess(w, r) {
		return
	}
	version := a.opts.Vault.AuthorizationVersion()
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	view, err := a.opts.Bookmarks.Bookmark(ctx, r.PathValue("id"))
	if err != nil {
		bookmarkError(w, err)
		return
	}
	if version != a.opts.Vault.AuthorizationVersion() {
		apiError(w, 409, "account_changed")
		return
	}
	replyJSON(w, 200, view)
}

func (a *accountHandlers) setCardBookmark(w http.ResponseWriter, r *http.Request) {
	var input BookmarkSettingRequest
	if !readJSON(w, r, &input) || !a.bookmarkAccess(w, r) {
		return
	}
	if input.Enabled == nil || input.Revision == nil {
		apiError(w, 400, "invalid_bookmark_setting")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	view, err := a.opts.Bookmarks.SetBookmark(ctx, bookmarks.Change{CardID: r.PathValue("id"), Enabled: *input.Enabled, Revision: *input.Revision, Now: a.opts.Now().UnixMilli()})
	if err != nil {
		bookmarkError(w, err)
		return
	}
	replyJSON(w, 200, view)
}

func bookmarkError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, bookmarks.ErrChanged):
		apiError(w, 409, "bookmark_changed")
	case errors.Is(err, bookmarks.ErrUnavailable):
		apiError(w, 409, "bookmark_unavailable")
	default:
		apiError(w, 503, "bookmarks_unavailable")
	}
}
