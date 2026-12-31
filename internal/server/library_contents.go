package server

import (
	"context"
	"kitandbard/internal/library"
	"net/http"
	"time"
)

type contentSource interface {
	Contents(context.Context) (library.ContentIndex, error)
}

func (a *accountHandlers) libraryContents(w http.ResponseWriter, r *http.Request) {
	if !a.libraryAccess(w, r) {
		return
	}
	source, ok := a.opts.Library.(contentSource)
	if !ok {
		replyJSON(w, 200, library.ContentIndex{Titles: []library.ContentTitle{}})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	index, err := source.Contents(ctx)
	if err != nil {
		libraryError(w, err)
		return
	}
	if !a.libraryAccess(w, r) {
		return
	}
	replyCompressedJSON(w, r, 200, index)
}
