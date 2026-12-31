package server

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"kitandbard/internal/reviewvideo"
)

type ReviewEncoder interface {
	Widths(context.Context, string) ([]int, error)
	Render(context.Context, reviewvideo.Job) ([]byte, error)
}

func (a *accountHandlers) reviewWidths(w http.ResponseWriter, r *http.Request) {
	widths := []int{}
	if worker := a.opts.ReviewEncoder; worker != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		got, err := worker.Widths(ctx, r.URL.Query().Get("shape"))
		if err != nil {
			reviewVideoError(w, err)
			return
		}
		widths = got
	}
	replyJSON(w, http.StatusOK, struct {
		Widths []int `json:"widths"`
	}{widths})
}

func (a *accountHandlers) renderReview(w http.ResponseWriter, r *http.Request) {
	if a.opts.ReviewEncoder == nil {
		apiError(w, http.StatusServiceUnavailable, "video_unavailable")
		return
	}
	var job reviewvideo.Job
	if !readJSON(w, r, &job) {
		return
	}
	if !job.Valid() {
		apiError(w, http.StatusBadRequest, "invalid_review_video")
		return
	}
	if err := http.NewResponseController(w).SetWriteDeadline(a.opts.Now().Add(reviewvideo.Timeout + time.Minute)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		reviewVideoError(w, err)
		return
	}
	data, err := a.opts.ReviewEncoder.Render(r.Context(), job)
	if err != nil {
		reviewVideoError(w, err)
		return
	}
	w.Header().Set("Content-Type", "video/mp4")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	_, _ = w.Write(data)
}

func reviewVideoError(w http.ResponseWriter, err error) {
	if errors.Is(err, reviewvideo.ErrBusy) {
		apiError(w, http.StatusConflict, "video_busy")
		return
	}
	apiError(w, http.StatusServiceUnavailable, "video_unavailable")
}
