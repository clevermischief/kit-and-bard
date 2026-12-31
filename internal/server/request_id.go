package server

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"kitandbard/internal/reqid"
)

// RequestID returns the opaque correlation identifier attached to the request context.
func RequestID(ctx context.Context) string {
	return reqid.From(ctx)
}

func newRequestID(r io.Reader) string {
	if r == nil {
		r = rand.Reader
	}
	var buf [8]byte
	if _, err := io.ReadFull(r, buf[:]); err != nil {
		return "0000000000000000"
	}
	return hex.EncodeToString(buf[:])
}

type statusWriter struct {
	http.ResponseWriter
	status    int
	errorCode string
}

type errorCodeRecorder interface {
	recordErrorCode(code string)
}

func (w *statusWriter) recordErrorCode(code string) {
	w.errorCode = code
}

func (w *statusWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(p []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(p)
}

func (w *statusWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

// safeLogPath redacts secret-bearing URL path segments before logging.
func safeLogPath(path string) string {
	if strings.HasPrefix(path, jukeboxPagePrefix) {
		return jukeboxPagePrefix + "[REDACTED]"
	}
	return path
}

// requestCorrelation attaches an opaque request_id to every HTTP request and response
// (X-Request-ID) and logs server-side 5xx failures with that correlation ID.
func requestCorrelation(logger *slog.Logger, random io.Reader, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := newRequestID(random)
		w.Header().Set("X-Request-ID", id)
		sw := &statusWriter{ResponseWriter: w}
		ctx := reqid.With(r.Context(), id)
		next.ServeHTTP(sw, r.WithContext(ctx))
		if logger != nil && sw.status >= http.StatusInternalServerError {
			attrs := []any{
				"method", r.Method,
				"path", safeLogPath(r.URL.Path),
				"status", sw.status,
			}
			if sw.errorCode != "" {
				attrs = append(attrs, "error_code", sw.errorCode)
			}
			logger.WarnContext(ctx, "request failed", attrs...)
		}
	})
}
