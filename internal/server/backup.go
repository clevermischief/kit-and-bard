package server

import (
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"strconv"
	"time"

	"kitandbard/internal/backup"
	"kitandbard/internal/storage"
)

// BackupSource builds the Settings backup download.
type BackupSource interface {
	Offer() backup.Offer
	Build(context.Context, backup.Spec) (backup.Ready, error)
	Take(token string) (*os.File, backup.Ready, error)
	Done(*os.File) error
}

func (a *accountHandlers) backupOffer(w http.ResponseWriter, _ *http.Request) {
	if a.opts.Backup == nil {
		apiError(w, http.StatusServiceUnavailable, "backup_unavailable")
		return
	}
	replyJSON(w, http.StatusOK, a.opts.Backup.Offer())
}

func (a *accountHandlers) buildBackup(w http.ResponseWriter, r *http.Request) {
	if a.opts.Backup == nil {
		apiError(w, http.StatusServiceUnavailable, "backup_unavailable")
		return
	}
	var req backup.Spec
	if !readJSON(w, r, &req) {
		return
	}
	const buildTime = 5 * time.Minute
	if !a.backupDeadline(w, buildTime+10*time.Second) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), buildTime)
	defer cancel()
	ready, err := a.opts.Backup.Build(ctx, req)
	if errors.Is(err, storage.ErrBackupMedia) {
		apiError(w, http.StatusServiceUnavailable, "backup_media_unavailable")
		return
	}
	for _, known := range []error{backup.ErrPasswordShort, backup.ErrPasswordLong, backup.ErrPasswordCharacters, backup.ErrPasswordCommon,
		backup.ErrPasswordRepetitive, backup.ErrPasswordSequential, backup.ErrPasswordContext, backup.ErrFileName, backup.ErrNoEncryption} {
		if errors.Is(err, known) {
			apiError(w, http.StatusBadRequest, known.Error())
			return
		}
	}
	if err != nil {
		a.logger.WarnContext(r.Context(), "backup not built", "error", err)
		apiError(w, http.StatusServiceUnavailable, "backup_unavailable")
		return
	}
	replyJSON(w, http.StatusCreated, ready)
}

// downloadBackup serves a built file once, then deletes it.
func (a *accountHandlers) downloadBackup(w http.ResponseWriter, r *http.Request) {
	if a.opts.Backup == nil {
		apiError(w, http.StatusServiceUnavailable, "backup_unavailable")
		return
	}
	if !a.backupDeadline(w, transferTime) {
		return
	}
	f, ready, err := a.opts.Backup.Take(r.PathValue("token"))
	if err != nil {
		apiError(w, http.StatusNotFound, "backup_not_found")
		return
	}
	defer func() {
		if err := a.opts.Backup.Done(f); err != nil {
			a.logger.WarnContext(r.Context(), "served backup not removed")
		}
	}()
	h := w.Header()
	h.Set("Content-Type", "application/octet-stream")
	h.Set("Content-Length", strconv.FormatInt(ready.Size, 10))
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": ready.FileName}))
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	if _, err := io.Copy(w, f); err != nil {
		a.logger.WarnContext(r.Context(), "backup download interrupted")
	}
}

// Studio originals can make both the build and the download outlast the default response timeout.
func (a *accountHandlers) backupDeadline(w http.ResponseWriter, budget time.Duration) bool {
	err := http.NewResponseController(w).SetWriteDeadline(a.opts.Now().Add(budget))
	if err != nil && !errors.Is(err, http.ErrNotSupported) {
		apiError(w, http.StatusServiceUnavailable, "backup_unavailable")
		return false
	}
	return true
}
