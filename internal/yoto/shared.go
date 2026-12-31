package yoto

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"runtime/debug"
)

type readFlight struct {
	done    chan struct{}
	cancel  context.CancelFunc
	waiters int
	result  []byte
	err     error
}

func (a API) sharedRead(ctx context.Context, token string, ar apiRequest) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// Tokens themselves never become map keys. Account, server identity and
	// credential version are all scoped, even for apparently public metadata.
	sum := sha256.Sum256([]byte(a.accountID + "\x00" + a.Base + "\x00" + ar.path + "\x00" + token))
	key := hex.EncodeToString(sum[:])
	c := a.controls
	c.mu.Lock()
	if c.closed || c.root.Err() != nil {
		c.mu.Unlock()
		return nil, context.Canceled
	}
	f := c.flights[key]
	if f == nil {
		if c.active >= 32 {
			c.mu.Unlock()
			return nil, errors.New("shared read capacity reached")
		}
		work, cancel := c.withBudget(c.root)
		f = &readFlight{done: make(chan struct{}), cancel: cancel}
		c.flights[key] = f
		c.beginLocked()
		go a.runShared(work, key, f, token, ar)
	}
	f.waiters++
	c.mu.Unlock()
	select {
	case <-ctx.Done():
		c.mu.Lock()
		f.waiters--
		if f.waiters == 0 {
			if c.flights[key] == f {
				delete(c.flights, key)
			}
			f.cancel()
		}
		c.mu.Unlock()
		return nil, ctx.Err()
	case <-f.done:
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return bytes.Clone(f.result), f.err
	}
}

func (a API) runShared(ctx context.Context, key string, f *readFlight, token string, ar apiRequest) {
	c := a.controls
	defer func() {
		if recover() != nil {
			f.err = errors.New("shared upstream read failed")
			c.opts.Logger.ErrorContext(ctx, "shared upstream read panicked", "stack", string(debug.Stack()))
		}
		f.cancel()
		c.mu.Lock()
		if c.flights[key] == f {
			delete(c.flights, key)
		}
		close(f.done)
		c.finishLocked()
		c.mu.Unlock()
	}()
	f.result, f.err = a.readWithRetry(ctx, token, ar)
}
