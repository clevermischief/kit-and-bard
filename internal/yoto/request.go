package yoto

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// ErrScopeMissing means the account did not grant the necessary API permission.
var ErrScopeMissing = errors.New("yoto: required scope missing")

func (e *APIError) Is(target error) bool {
	return (e.Status == http.StatusUnauthorized && target == ErrSignInRequired) ||
		(e.Status == http.StatusForbidden && target == ErrScopeMissing) ||
		(e.Status == http.StatusTooManyRequests && target == ErrRateLimited)
}

func (a API) once(ctx context.Context, token string, ar apiRequest) ([]byte, int, time.Duration, error) {
	var body io.Reader
	if ar.body != nil {
		body = bytes.NewReader(ar.body)
	}
	req, err := http.NewRequestWithContext(ctx, ar.method, a.Base+ar.path, body)
	if err != nil {
		return nil, 0, 0, errors.New("invalid upstream request")
	}
	if !safeRead(ar.method, ar.path) {
		req.GetBody = nil // Do not let net/http replay a mutation body on a reused connection.
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	if ar.body != nil {
		req.Header.Set("Content-Type", cmp.Or(ar.contentType, "application/json"))
	}
	resp, err := a.HTTP.Do(req)
	if err != nil {
		return nil, 0, 0, fmt.Errorf("yoto %s %s: %w", ar.method, pathLabel(ar.path), redactURLError(err))
	}
	defer func() { _ = resp.Body.Close() }()
	var delay time.Duration
	if a.controls != nil {
		delay, _ = retryAfter(resp.Header.Get("Retry-After"), a.controls.opts.Now())
	}
	if resp.StatusCode/100 != 2 {
		return nil, resp.StatusCode, delay, &APIError{Method: ar.method, Path: pathLabel(ar.path), Status: resp.StatusCode, RetryAfter: delay}
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxAPIBody+1))
	if err != nil {
		if ctx.Err() != nil {
			return nil, resp.StatusCode, 0, ctx.Err()
		}
		return nil, resp.StatusCode, 0, errors.New("cannot read upstream response")
	}
	if len(raw) > maxAPIBody {
		return nil, resp.StatusCode, 0, errors.New("upstream response exceeds size limit")
	}
	return raw, resp.StatusCode, 0, nil
}
