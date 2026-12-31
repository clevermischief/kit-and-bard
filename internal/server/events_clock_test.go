package server

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

type deadlineRecorder struct {
	*httptest.ResponseRecorder
	deadlines []time.Time
	failWrite bool
}

func (w *deadlineRecorder) SetWriteDeadline(at time.Time) error {
	w.deadlines = append(w.deadlines, at)
	return nil
}

func (w *deadlineRecorder) Write(body []byte) (int, error) {
	if w.failWrite {
		return 0, errors.New("blocked client")
	}
	return w.ResponseRecorder.Write(body)
}

func TestIdleSSEHeartbeatsOwnDeadlinesAndCancel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		w := &deadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
		a := &accountHandlers{opts: AccountOptions{AuthMode: "none", Now: time.Now}}
		client := &playerSubscription{queue: make(chan playerEvent, 32), done: make(chan struct{})}
		req := httptest.NewRequestWithContext(ctx, "GET", "/api/v1/events", nil)
		done := make(chan struct{})
		go func() { defer close(done); a.deliverPlayerEvents(w, req, client) }()
		synctest.Wait()
		time.Sleep(75 * time.Second)
		synctest.Wait()
		if strings.Count(w.Body.String(), ": keepalive\n\n") != 3 {
			t.Fatal("stream did not survive the ordinary 30-second write timeout")
		}
		if len(w.deadlines) != 8 {
			t.Fatalf("write deadlines = %d, want set/clear for four writes", len(w.deadlines))
		}
		for i := 0; i < len(w.deadlines); i += 2 {
			if w.deadlines[i].IsZero() || !w.deadlines[i+1].IsZero() {
				t.Fatal("stream failed to bound writes and clear idle deadlines")
			}
		}
		cancel()
		<-done
	})
}

func TestSSEWriteFailureReleasesHandler(t *testing.T) {
	a := &accountHandlers{opts: AccountOptions{AuthMode: "none", Now: time.Now}}
	w := &deadlineRecorder{ResponseRecorder: httptest.NewRecorder(), failWrite: true}
	client := &playerSubscription{queue: make(chan playerEvent, 32), done: make(chan struct{})}
	a.deliverPlayerEvents(w, httptest.NewRequestWithContext(t.Context(), "GET", "/api/v1/events", nil), client)
	if len(w.deadlines) != 1 {
		t.Fatal("failed stream kept writing")
	}
}
