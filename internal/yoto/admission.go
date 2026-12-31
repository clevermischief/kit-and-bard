package yoto

import (
	"context"
	"errors"
	"io"
	"net/http"
	"sync"
	"sync/atomic"
)

type accountTransport struct {
	owner   *Controls
	account string
}

func (t *accountTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	c := t.owner
	c.mu.Lock()
	if c.closed || c.root.Err() != nil {
		c.mu.Unlock()
		return nil, &NotSentError{Cause: context.Canceled}
	}
	c.beginLocked()
	c.mu.Unlock()
	ctx, cancel := c.withBudget(req.Context())
	stop := context.AfterFunc(c.root, cancel)
	var once sync.Once
	release := func() {
		once.Do(func() {
			stop()
			cancel()
			c.mu.Lock()
			c.finishLocked()
			c.mu.Unlock()
		})
	}
	transferred := false
	defer func() {
		if !transferred {
			release()
		}
	}()
	ticket, err := c.admit(ctx, t.account)
	if err != nil {
		release()
		return nil, &NotSentError{Cause: err}
	}
	resp, err := c.transport.RoundTrip(req.Clone(ctx))
	if err != nil {
		if errors.Is(err, context.Canceled) {
			c.canceledProbe(t.account, ticket)
		} else {
			c.observe(t.account, ticket, 0, true)
		}
		release()
		return resp, err
	}
	delay, _ := retryAfter(resp.Header.Get("Retry-After"), c.opts.Now())
	if !transient(resp.StatusCode) {
		delay = 0
	}
	resp.Body = &admittedBody{ReadCloser: resp.Body, release: func(failed bool) {
		c.observe(t.account, ticket, delay, transient(resp.StatusCode) || failed)
		release()
	}}
	transferred = true // The response body owns cleanup until its caller closes it.
	return resp, nil
}

type admittedBody struct {
	io.ReadCloser
	release   func(bool)
	failed    atomic.Bool
	closeOnce sync.Once
	closeErr  error
}

func (b *admittedBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if err != nil && err != io.EOF {
		b.failed.Store(true)
	}
	return n, err
}

func (b *admittedBody) Close() error {
	b.closeOnce.Do(func() {
		b.closeErr = b.ReadCloser.Close()
		b.release(b.failed.Load() || b.closeErr != nil)
	})
	return b.closeErr
}

func (c *Controls) canceledProbe(account string, ticket admission) {
	c.mu.Lock()
	defer c.mu.Unlock()
	a := c.accounts[account]
	if a.epoch == ticket.epoch && ticket.probe {
		a.probing = false
	}
}

// NotSentError proves admission refused the call or the refresh body was sealed unread.
// It lets the vault clear an unspent marker without replaying a refresh request.
type NotSentError struct {
	Cause      error
	BeforeBody bool // transport failed before it could obtain any refresh credentials
}

func (e *NotSentError) Error() string { return "yoto request not sent: " + e.Cause.Error() }
func (e *NotSentError) Unwrap() error { return e.Cause }
