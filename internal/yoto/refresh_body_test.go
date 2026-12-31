package yoto

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type refreshAttempt struct {
	read, answer bool
	body         io.ReadCloser
}

func (a *refreshAttempt) transport(t *testing.T) http.RoundTripper {
	return transportFunc(func(req *http.Request) (*http.Response, error) {
		if req.GetBody != nil {
			t.Fatal("refresh body is replayable")
		}
		a.body = req.Body
		if a.read {
			if _, err := a.body.Read(make([]byte, 1)); err != nil {
				t.Fatal(err)
			}
		}
		if a.answer {
			return answer(503, "unavailable"), nil
		}
		return nil, context.DeadlineExceeded
	})
}

func TestRefreshProofRequiresUnreadBodyAndNoResponse(t *testing.T) {
	t.Run("before read", func(t *testing.T) { checkRefreshProof(t, refreshAttempt{}, true) })
	t.Run("after partial read", func(t *testing.T) { checkRefreshProof(t, refreshAttempt{read: true}, false) })
	t.Run("response before read", func(t *testing.T) { checkRefreshProof(t, refreshAttempt{answer: true}, false) })
}

func checkRefreshProof(t *testing.T, attempt refreshAttempt, wantUnsent bool) {
	t.Helper()
	controls, clock := controlled(t, fastPolicy(), attempt.transport(t))
	client, err := controls.Client("default")
	if err != nil {
		t.Fatal(err)
	}
	oauth := OAuth{HTTP: client, LoginBase: "https://login.invalid"}
	_, err = oauth.Refresh(t.Context(), clock.Now(), "test-secret")
	var unsent *NotSentError
	if err == nil || errors.As(err, &unsent) != wantUnsent {
		t.Fatal("wrong refresh classification")
	}
	if wantUnsent {
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatal("timeout lost")
		}
		if n, err := attempt.body.Read(make([]byte, 100)); n != 0 || !errors.Is(err, io.ErrClosedPipe) {
			t.Fatal("a late reader obtained a credential")
		}
	}
	if err := attempt.body.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestRefreshSealRacesTransportRead(t *testing.T) {
	for range 100 {
		body := &refreshBody{body: io.NopCloser(strings.NewReader("credential"))}
		result := make(chan int)
		go func() { n, _ := body.Read(make([]byte, 1)); result <- n }()
		safe := body.sealUnread()
		if n := <-result; safe != (n == 0) {
			t.Fatal("read and proof disagree")
		}
	}
}
