// Package reqid carries opaque correlation identifiers across HTTP, domain, storage and
// background work without creating import cycles. A log handler adds them to every entry
// written with a context, so callers never attach them by hand.
package reqid

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
)

type (
	requestKey struct{}
	jobKey     struct{}
	job        struct{ name, id string }
)

// With returns a derived context carrying a request's id. Empty IDs leave ctx unchanged.
func With(ctx context.Context, id string) context.Context {
	if id == "" {
		return ctx
	}
	return context.WithValue(ctx, requestKey{}, id)
}

// From returns the request identifier stored on ctx, or "".
func From(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	id, _ := ctx.Value(requestKey{}).(string)
	return id
}

// Job returns a derived context for one round of background work, such as one save or one
// poll. Everything that round logs, in any package, shares the fresh job_id.
func Job(ctx context.Context, name string) context.Context {
	var id [8]byte
	_, _ = rand.Read(id[:]) // crypto/rand never fails (Go 1.24).
	return context.WithValue(ctx, jobKey{}, job{name: name, id: hex.EncodeToString(id[:])})
}

type handler struct{ inner slog.Handler }

// NewHandler wraps inner so entries logged with a context carry its request_id, job and job_id.
func NewHandler(inner slog.Handler) slog.Handler { return handler{inner: inner} }

func (h handler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.inner.Enabled(ctx, level)
}

func (h handler) Handle(ctx context.Context, record slog.Record) error {
	if id := From(ctx); id != "" {
		record = record.Clone()
		record.AddAttrs(slog.String("request_id", id))
	}
	if ctx != nil {
		if j, ok := ctx.Value(jobKey{}).(job); ok {
			record = record.Clone()
			record.AddAttrs(slog.String("job", j.name), slog.String("job_id", j.id))
		}
	}
	return h.inner.Handle(ctx, record)
}

func (h handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return handler{inner: h.inner.WithAttrs(attrs)}
}

func (h handler) WithGroup(name string) slog.Handler {
	return handler{inner: h.inner.WithGroup(name)}
}
