package yoto

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
)

// The Done observation proves a caller has reached its cancelable wait. This
// coordinates concurrency without sleeps or production-only testing hooks.
type observedContext struct {
	context.Context
	selected chan struct{}
	once     sync.Once
}

func (c *observedContext) Done() <-chan struct{} {
	c.once.Do(func() { close(c.selected) })
	return c.Context.Done()
}

func TestConcurrentMetadataSharesOneReadAndCancellationIsIndependent(t *testing.T) {
	var calls atomic.Int32
	release := make(chan struct{})
	c, _ := controlled(t, fastPolicy(), transportFunc(func(req *http.Request) (*http.Response, error) {
		calls.Add(1)
		select {
		case <-release:
			return answer(200, `{"title":"shared"}`), nil
		case <-req.Context().Done():
			return nil, req.Context().Err()
		}
	}))
	a := managedAPI(t, c, "one")
	first, cancel := context.WithCancel(t.Context())
	var wg sync.WaitGroup
	results := make([]json.RawMessage, 20)
	errorsFound := make([]error, 20)
	for i := 0; i < 20; i++ {
		parent := t.Context()
		if i == 0 {
			parent = first
		}
		ctx := &observedContext{Context: parent, selected: make(chan struct{})}
		wg.Go(func() { results[i], errorsFound[i] = a.GetRaw(ctx, "private", "/card/shared") })
		<-ctx.selected
	}
	cancel() // Canceling the first caller must not cancel the other nineteen.
	close(release)
	wg.Wait()
	if !errors.Is(errorsFound[0], context.Canceled) {
		t.Fatal("first caller ignored cancellation")
	}
	for i := 1; i < 20; i++ {
		if errorsFound[i] != nil || string(results[i]) != `{"title":"shared"}` {
			t.Fatalf("caller %d: %v", i, errorsFound[i])
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("duplicate upstream reads = %d", calls.Load())
	}
	results[1][0] = '!'
	if results[2][0] != '{' {
		t.Fatal("callers share mutable result bytes")
	}
	if _, err := a.GetRaw(t.Context(), "private", "/card/shared"); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 {
		t.Fatal("completed metadata was cached instead of refetched")
	}
}

func TestMetadataNeverCrossesAccountsCredentialsOrServers(t *testing.T) {
	var calls atomic.Int32
	release := make(chan struct{})
	c, _ := controlled(t, fastPolicy(), transportFunc(func(req *http.Request) (*http.Response, error) {
		calls.Add(1)
		select {
		case <-release:
			return answer(200, `{"title":"scoped"}`), nil
		case <-req.Context().Done():
			return nil, req.Context().Err()
		}
	}))
	a := managedAPI(t, c, "one")
	b := managedAPI(t, c, "two")
	otherServer := a
	otherServer.Base = "http://another.test"
	var wg sync.WaitGroup
	for _, request := range []struct {
		api   API
		token string
	}{{a, "old"}, {a, "new"}, {b, "old"}, {otherServer, "old"}} {
		ctx := &observedContext{Context: t.Context(), selected: make(chan struct{})}
		wg.Go(func() {
			if _, err := request.api.GetRaw(ctx, request.token, "/card/same"); err != nil {
				t.Error(err)
			}
		})
		<-ctx.selected
	}
	close(release)
	wg.Wait()
	if calls.Load() != 4 {
		t.Fatalf("credential/account/server boundaries merged: %d calls", calls.Load())
	}
}

func TestLastWaiterCancellationStopsWorkerAndCloseJoinsIt(t *testing.T) {
	started := make(chan struct{})
	canceled := make(chan struct{})
	c, _ := controlled(t, fastPolicy(), transportFunc(func(req *http.Request) (*http.Response, error) {
		close(started)
		<-req.Context().Done()
		close(canceled)
		return nil, req.Context().Err()
	}))
	a := managedAPI(t, c, "one")
	ctx, cancel := context.WithCancel(t.Context())
	result := make(chan error, 1)
	var wg sync.WaitGroup
	wg.Go(func() { _, err := a.GetRaw(ctx, "private", "/card/cancel"); result <- err })
	<-started
	cancel()
	if err := <-result; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	<-canceled
	wg.Wait()
	if err := c.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := a.GetRaw(t.Context(), "private", "/card/cancel"); !errors.Is(err, context.Canceled) {
		t.Fatal("closed service accepted work")
	}
}

func TestSharedWorkerPanicIsContainedAndDoesNotLeakResourcesOrValues(t *testing.T) {
	c, _ := controlled(t, fastPolicy(), transportFunc(func(*http.Request) (*http.Response, error) { panic("credential-value-must-not-escape") }))
	_, err := managedAPI(t, c, "one").GetRaw(t.Context(), "private", "/card/panic")
	if err == nil || err.Error() != "shared upstream read failed" {
		t.Fatal("panic escaped its boundary")
	}
	if err := c.Close(t.Context()); err != nil {
		t.Fatal("panic leaked an owned worker")
	}
}
