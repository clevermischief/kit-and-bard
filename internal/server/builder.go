package server

import (
	"context"
	"errors"
	"math"
	"net/http"
	"strconv"
	"time"

	"kitandbard/internal/builder"
	"kitandbard/internal/icons"
	"kitandbard/internal/studio"
	"kitandbard/internal/yoto"
)

// BuilderService is the MYO builder as the routes use it.
type BuilderService interface {
	BuilderDrafts
	BuilderProgress
	BuilderCards
	BuilderUploads
	BuilderCardLibrary
}

// BuilderCardLibrary is the household's own cards as the builder uses them.
type BuilderCardLibrary interface {
	BuilderReuse
	BuilderChecks
	BuilderEdits
	BuilderIconCatalog
	BuilderPixelLab
}

// BuilderPixelLab saves Pixel Lab's icons and keeps its drawings.
type BuilderPixelLab interface {
	BuilderIconSaving
	BuilderDrawings
	BuilderCoverKeeping
	FetchPicture(ctx context.Context, raw string) ([]byte, string, error)
	ConvertIcon(ctx context.Context, data []byte, fit icons.Fit, frames icons.Frames) (studio.ConvertedIcon, error)
}

// BuilderEdits opens a published card as a draft and puts back its body from before the
// last update made here.
type BuilderEdits interface {
	BuilderHistory
	EditCard(ctx context.Context, cardID string) (studio.Draft, error)
	UndoUpdate(ctx context.Context, cardID string) error
}

// BuilderDrafts reads and edits drafts.
type BuilderDrafts interface {
	Limits() builder.Limits
	Drafts(ctx context.Context) ([]studio.Draft, error)
	Draft(ctx context.Context, id int64) (studio.Draft, error)
	CreateDraft(ctx context.Context, d builder.Draft) (studio.Draft, error)
	UpdateDraft(ctx context.Context, id, revision int64, d builder.Draft) (studio.Draft, error)
}

// BuilderProgress says how a draft's audio stands, and which cards the server added by
// itself.
type BuilderProgress interface {
	Standing(d builder.Draft) (builder.Draft, studio.Progress)
	Added() []studio.Added
}

// BuilderCards removes drafts and makes their cards.
type BuilderCards interface {
	DeleteDraft(ctx context.Context, id, revision int64) error
	Publish(ctx context.Context, id, revision int64) (studio.Published, error)
}

// BuilderReuse lists the card library and the audio uploaded here, and plays a library
// track on the parent's device.
type BuilderReuse interface {
	Audio(ctx context.Context) ([]studio.Audio, error)
	Library(ctx context.Context) ([]studio.LibraryCard, error)
	ListenURL(ctx context.Context, cardID, chapterKey, trackKey string) (string, error)
	ListenAudio(ctx context.Context, sha256 string) (string, error)
}

// BuilderChecks reads the household's own cards again on request and checks stream
// addresses.
type BuilderChecks interface {
	IndexState() studio.Indexing
	RefreshIndex(force bool)
	CheckStream(ctx context.Context, raw string, fresh bool) (studio.StreamCheck, error)
}

// BuilderUploads hands out upload URLs and follows transcodes.
type BuilderUploads interface {
	Slot(ctx context.Context) (yoto.UploadSlot, error)
	Sent(id, filename string, loudnorm bool) (studio.Upload, error)
	UploadState(id string) (studio.Upload, bool)
}

// builderPublishTimeout covers making several cards, one Yoto call each.
const builderPublishTimeout = 2 * time.Minute

func (a *accountHandlers) mountBuilder(mux *http.ServeMux) {
	mux.Handle("GET /api/v1/builder/drafts", a.require(true, http.HandlerFunc(a.builderDrafts)))
	mux.Handle("POST /api/v1/builder/drafts", a.require(true, http.HandlerFunc(a.createBuilderDraft)))
	mux.Handle("GET /api/v1/builder/drafts/{id}", a.require(true, http.HandlerFunc(a.builderDraft)))
	mux.Handle("PUT /api/v1/builder/drafts/{id}", a.require(true, http.HandlerFunc(a.updateBuilderDraft)))
	mux.Handle("DELETE /api/v1/builder/drafts/{id}", a.require(true, http.HandlerFunc(a.deleteBuilderDraft)))
	mux.Handle("POST /api/v1/builder/drafts/{id}/publish", a.require(true, http.HandlerFunc(a.publishBuilderDraft)))
	mux.Handle("POST /api/v1/builder/upload-url", a.require(true, http.HandlerFunc(a.builderUploadSlot)))
	mux.Handle("POST /api/v1/builder/uploads/{id}/sent", a.require(true, http.HandlerFunc(a.builderUploadSent)))
	mux.Handle("GET /api/v1/builder/uploads/{id}", a.require(true, http.HandlerFunc(a.builderUploadState)))
	mux.Handle("GET /api/v1/builder/library", a.require(true, http.HandlerFunc(a.builderLibrary)))
	mux.Handle("POST /api/v1/builder/library/refresh", a.require(true, http.HandlerFunc(a.refreshBuilderAudio)))
	mux.Handle("POST /api/v1/builder/library/{id}/listen", a.require(true, http.HandlerFunc(a.builderListen)))
	mux.Handle("POST /api/v1/builder/audio/listen", a.require(true, http.HandlerFunc(a.builderAudioListen)))
	mux.Handle("POST /api/v1/builder/library/{id}/edit", a.require(true, http.HandlerFunc(a.editLibraryCard)))
	mux.Handle("POST /api/v1/builder/library/{id}/undo", a.require(true, http.HandlerFunc(a.undoLibraryCard)))
	mux.Handle("POST /api/v1/builder/streams/check", a.require(true, http.HandlerFunc(a.checkBuilderStream)))
	a.mountCovers(mux)
	mux.Handle("GET /api/v1/builder/icons", a.require(true, http.HandlerFunc(a.builderIcons)))
	mux.Handle("POST /api/v1/builder/icons", a.require(true, http.HandlerFunc(a.saveBuilderIcon)))
	mux.Handle("PUT /api/v1/builder/icons/{mediaId}/name", a.require(true, http.HandlerFunc(a.nameBuilderIcon)))
	mux.Handle("POST /api/v1/builder/icons/fetch", a.require(true, http.HandlerFunc(a.fetchBuilderPicture)))
	mux.Handle("POST /api/v1/builder/icons/convert", a.require(true, http.HandlerFunc(a.convertBuilderIcon)))
	a.mountDrawings(mux)
	a.mountCardHistory(mux)
	mux.Handle("POST /api/v1/builder/web-icons/check", a.require(true, http.HandlerFunc(a.checkBuilderWebIcon)))
}

func (a *accountHandlers) builderReady(w http.ResponseWriter) bool {
	if a.opts.Builder == nil {
		apiError(w, http.StatusServiceUnavailable, "builder_unavailable")
		return false
	}
	return true
}

func (a *accountHandlers) builderDrafts(w http.ResponseWriter, r *http.Request) {
	if !a.builderReady(w) {
		return
	}
	all, err := a.opts.Builder.Drafts(r.Context())
	if err != nil {
		builderError(w, err)
		return
	}
	lim := a.opts.Builder.Limits()
	list := BuilderDraftList{Drafts: make([]BuilderDraftSummary, 0, len(all)), Limits: builderLimits(lim),
		Added: builderAdded(a.opts.Builder.Added()), Fitting: a.builderFitting(r.Context()), Fetching: a.builderFetching(r.Context())}
	for _, d := range all {
		list.Drafts = append(list.Drafts, a.builderSummary(d, lim))
	}
	numerals, err := a.opts.Builder.Numerals(r.Context())
	if err != nil {
		builderError(w, err)
		return
	}
	list.Numerals = make([]BuilderIcon, len(numerals))
	for i, ref := range numerals {
		if url := a.artworkURL(yoto.IconImageURL(ref), ""); ref != "" && url != "" {
			list.Numerals[i] = BuilderIcon{Icon: ref, URL: url}
		}
	}
	replyJSON(w, http.StatusOK, list)
}

func (a *accountHandlers) createBuilderDraft(w http.ResponseWriter, r *http.Request) {
	var input BuilderDraftInput
	if !a.builderReady(w) || !readJSON(w, r, &input) {
		return
	}
	d, err := a.opts.Builder.CreateDraft(r.Context(), input.Draft)
	if err != nil {
		builderError(w, err)
		return
	}
	replyJSON(w, http.StatusCreated, a.builderDraftView(d, a.opts.Builder.Limits()))
}

func (a *accountHandlers) builderDraft(w http.ResponseWriter, r *http.Request) {
	id, ok := a.builderDraftID(w, r)
	if !ok {
		return
	}
	d, err := a.opts.Builder.Draft(r.Context(), id)
	if err != nil {
		builderError(w, err)
		return
	}
	replyJSON(w, http.StatusOK, a.builderDraftView(d, a.opts.Builder.Limits()))
}

func (a *accountHandlers) updateBuilderDraft(w http.ResponseWriter, r *http.Request) {
	id, ok := a.builderDraftID(w, r)
	var input BuilderDraftInput
	if !ok || !readJSON(w, r, &input) {
		return
	}
	if input.Revision < 1 {
		apiError(w, http.StatusBadRequest, "invalid_builder_request")
		return
	}
	d, err := a.opts.Builder.UpdateDraft(r.Context(), id, input.Revision, input.Draft)
	if err != nil {
		builderError(w, err)
		return
	}
	replyJSON(w, http.StatusOK, a.builderDraftView(d, a.opts.Builder.Limits()))
}

func (a *accountHandlers) deleteBuilderDraft(w http.ResponseWriter, r *http.Request) {
	id, ok := a.builderDraftID(w, r)
	if !ok {
		return
	}
	revision, err := strconv.ParseInt(r.URL.Query().Get("revision"), 10, 64)
	if err != nil || revision < 1 {
		apiError(w, http.StatusBadRequest, "invalid_builder_request")
		return
	}
	if err := a.opts.Builder.DeleteDraft(r.Context(), id, revision); err != nil {
		builderError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *accountHandlers) publishBuilderDraft(w http.ResponseWriter, r *http.Request) {
	id, ok := a.builderDraftID(w, r)
	var input BuilderRevisionRequest
	if !ok || !readJSON(w, r, &input) {
		return
	}
	if err := http.NewResponseController(w).SetWriteDeadline(a.opts.Now().Add(builderPublishTimeout + 5*time.Second)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		apiError(w, http.StatusServiceUnavailable, "builder_unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), builderPublishTimeout)
	defer cancel()
	published, err := a.opts.Builder.Publish(ctx, id, input.Revision)
	if err != nil {
		builderError(w, err)
		return
	}
	lim := a.opts.Builder.Limits()
	out := BuilderPublished{LibrarySyncFailed: published.LibrarySyncFailed, Draft: a.builderDraftView(published.Draft, lim), Cards: make([]BuilderPart, 0, len(published.Cards)), Finished: published.Finished}
	for i, c := range published.Cards {
		out.Cards = append(out.Cards, BuilderPart{Number: i + 1, Of: len(published.Cards), Title: c.Title, Items: c.Items,
			Seconds: int(math.Round(c.Seconds)), CardID: c.CardID})
	}
	replyJSON(w, http.StatusOK, out)
}

func (a *accountHandlers) builderUploadSlot(w http.ResponseWriter, r *http.Request) {
	if !a.builderReady(w) {
		return
	}
	slot, err := a.opts.Builder.Slot(r.Context())
	if err != nil {
		builderError(w, err)
		return
	}
	replyJSON(w, http.StatusOK, BuilderUploadSlot{UploadID: slot.ID, UploadURL: slot.URL})
}

func (a *accountHandlers) builderUploadSent(w http.ResponseWriter, r *http.Request) {
	var input BuilderSentRequest
	if !a.builderReady(w) || !readJSON(w, r, &input) {
		return
	}
	if len(input.Filename) > 1024 {
		apiError(w, http.StatusBadRequest, "invalid_builder_request")
		return
	}
	u, err := a.opts.Builder.Sent(r.PathValue("id"), input.Filename, input.Loudnorm)
	if err != nil {
		builderError(w, err)
		return
	}
	replyJSON(w, http.StatusAccepted, builderUpload(u))
}

func (a *accountHandlers) builderUploadState(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !a.builderReady(w) {
		return
	}
	if !studio.ValidUploadID(id) {
		apiError(w, http.StatusBadRequest, "invalid_builder_request")
		return
	}
	u, ok := a.opts.Builder.UploadState(id)
	if !ok {
		apiError(w, http.StatusNotFound, "upload_unknown") // send it again: the server may have restarted
		return
	}
	replyJSON(w, http.StatusOK, builderUpload(u))
}

func (a *accountHandlers) refreshBuilderAudio(w http.ResponseWriter, _ *http.Request) {
	if !a.builderReady(w) {
		return
	}
	a.opts.Builder.RefreshIndex(true)
	var state BuilderIndexState
	state.Indexing, state.IndexedAt = builderIndexing(a.opts.Builder.IndexState())
	replyJSON(w, http.StatusAccepted, state)
}

func (a *accountHandlers) checkBuilderStream(w http.ResponseWriter, r *http.Request) {
	var input BuilderStreamRequest
	if !a.builderReady(w) || !readJSON(w, r, &input) {
		return
	}
	checked, err := a.opts.Builder.CheckStream(r.Context(), input.URL, input.Fresh)
	if errors.Is(err, studio.ErrNoStreamCheck) {
		apiError(w, http.StatusServiceUnavailable, "builder_unavailable")
		return
	}
	if err != nil {
		builderError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	replyJSON(w, http.StatusOK, builderStreamCheck(checked))
}

func (a *accountHandlers) builderDraftID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	if !a.builderReady(w) {
		return 0, false
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		apiError(w, http.StatusBadRequest, "invalid_builder_request")
		return 0, false
	}
	return id, true
}

func builderError(w http.ResponseWriter, err error) {
	var problems builder.Problems
	switch {
	case errors.As(err, &problems):
		replyJSON(w, http.StatusUnprocessableEntity, BuilderError{Error: "invalid_draft", Problems: problems})
	case errors.Is(err, studio.ErrNotFound):
		apiError(w, http.StatusNotFound, "draft_not_found")
	case errors.Is(err, studio.ErrDraftFull):
		apiError(w, http.StatusInsufficientStorage, "draft_storage_full")
	case errors.Is(err, studio.ErrConflict):
		apiError(w, http.StatusConflict, "draft_changed")
	case errors.Is(err, studio.ErrCardChanged):
		apiError(w, http.StatusConflict, "card_changed")
	case errors.Is(err, studio.ErrSaveUncertain):
		apiError(w, http.StatusConflict, "card_save_uncertain")
	case errors.Is(err, studio.ErrNotEditable):
		apiError(w, http.StatusConflict, "card_not_editable")
	case errors.Is(err, studio.ErrInvalid), errors.Is(err, builder.ErrInvalid):
		apiError(w, http.StatusBadRequest, "invalid_builder_request")
	case errors.Is(err, studio.ErrCoverInvalid):
		apiError(w, http.StatusBadRequest, "cover_invalid")
	case errors.Is(err, studio.ErrIconsUnwritable):
		apiError(w, http.StatusServiceUnavailable, "builder_unavailable")
	case errors.Is(err, studio.ErrBusy):
		apiError(w, http.StatusTooManyRequests, "uploads_busy")
	case errors.Is(err, yoto.ErrScopeMissing):
		apiError(w, http.StatusForbidden, "studio_scope_missing")
	case errors.Is(err, yoto.ErrSignInRequired):
		apiError(w, http.StatusConflict, "studio_sign_in_required")
	default:
		apiError(w, http.StatusServiceUnavailable, "builder_unavailable")
	}
}
