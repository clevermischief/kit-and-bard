package yoto

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
)

// The refresh secret is only in this body. GetBody is nil. A RoundTripper may
// still be reading asynchronously when Do returns, so observing zero reads
// alone is insufficient. Seal the body against every future read first.
type refreshBody struct {
	body            io.ReadCloser
	mu              sync.Mutex
	started, sealed bool
}

func (*refreshBody) LogValue() slog.Value { return slog.StringValue("[REDACTED]") }

func (b *refreshBody) Read(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.sealed {
		return 0, io.ErrClosedPipe
	}
	b.started = true
	return b.body.Read(p)
}

func (b *refreshBody) Close() error { return b.body.Close() }

func (b *refreshBody) sealUnread() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.sealed = true
	return !b.started
}

func (o OAuth) sendTokenRequest(ctx context.Context, form url.Values, refresh bool) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.LoginBase+"/oauth/token",
		strings.NewReader(form.Encode()))
	if err != nil {
		return nil, fmt.Errorf("token request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.GetBody = nil // Authorization codes and refresh credentials must never be replayed.
	var body *refreshBody
	if refresh {
		body = &refreshBody{body: req.Body}
		req.Body = body
	}
	resp, err := o.HTTP.Do(req)
	if err == nil {
		return resp, nil
	}
	if body != nil && resp == nil && body.sealUnread() {
		var rejected *NotSentError
		if errors.As(err, &rejected) {
			return nil, rejected
		}
		// Keep URLs and raw transport messages out of errors returned to callers.
		cause := errors.New("connection failed before refresh")
		if ctxErr := ctx.Err(); ctxErr != nil {
			cause = ctxErr
		} else if errors.Is(err, context.DeadlineExceeded) {
			cause = context.DeadlineExceeded
		}
		return nil, &NotSentError{Cause: cause, BeforeBody: true}
	}
	return nil, fmt.Errorf("token request: %w", redactURLError(err))
}
