package yoto

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestRetryAfterFormsAndOverflow(t *testing.T) {
	now := time.Unix(1800000000, 0)
	for _, tc := range []struct {
		value string
		want  time.Duration
		valid bool
	}{
		{"2", 2 * time.Second, true}, {"0", 0, true}, {"-1", 0, false}, {"1.5", 0, false},
		{now.Add(7 * time.Second).UTC().Format(http.TimeFormat), 7 * time.Second, true},
		{now.Add(-time.Hour).UTC().Format(http.TimeFormat), 0, true}, {"garbage", 0, false},
	} {
		got, valid := retryAfter(tc.value, now)
		if got != tc.want || valid != tc.valid {
			t.Errorf("Retry-After %q: %s %v", tc.value, got, valid)
		}
	}
	if delay, ok := retryAfter(strings.Repeat("9", 100), now); !ok || delay < time.Hour {
		t.Fatal("huge delay overflowed")
	}
}

func TestKnownReadsRetryWithProviderFloorAndCloseEveryBody(t *testing.T) {
	var calls, closed atomic.Int32
	c, clock := controlled(t, fastPolicy(), transportFunc(func(*http.Request) (*http.Response, error) {
		n := calls.Add(1)
		resp := answer(503, `upstream secret must not escape`)
		if n == 1 {
			resp.Header.Set("Retry-After", "2")
		}
		if n == 4 {
			resp = answer(200, `{"devices":[]}`)
		}
		resp.Body = &countedBody{ReadCloser: resp.Body, closed: &closed}
		return resp, nil
	}))
	if _, err := managedAPI(t, c, "one").Devices(t.Context(), "private-token"); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 4 || closed.Load() != 4 {
		t.Fatalf("calls=%d closed=%d", calls.Load(), closed.Load())
	}
	if len(clock.waits) != 3 || clock.waits[0] != 2*time.Second || clock.waits[1] != time.Second || clock.waits[2] != 2*time.Second {
		t.Fatalf("delays %v", clock.waits)
	}
}

type countedBody struct {
	io.ReadCloser
	closed *atomic.Int32
}

func (b *countedBody) Close() error { b.closed.Add(1); return b.ReadCloser.Close() }

func TestNeverRetryAuthFailuresMutationsUploadSlotsOrUnknownEndpoints(t *testing.T) {
	for _, tc := range []struct {
		method, path string
		status       int
	}{
		{"GET", "/device-v2/devices/mine", 401}, {"GET", "/device-v2/devices/mine", 403},
		{"PUT", "/device-v2/player/config", 503}, {"POST", "/content", 503},
		{"GET", "/media/transcode/audio/uploadUrl", 503}, {"GET", "/unknown", 503},
	} {
		t.Run(tc.method+tc.path+http.StatusText(tc.status), func(t *testing.T) {
			var calls int
			c, _ := controlled(t, fastPolicy(), transportFunc(func(*http.Request) (*http.Response, error) { calls++; return answer(tc.status, `secret`), nil }))
			a := managedAPI(t, c, "one")
			err := a.doJSON(t.Context(), "private", apiRequest{method: tc.method, path: tc.path, body: []byte(`{}`)}, nil)
			var upstream *APIError
			if !errors.As(err, &upstream) || calls != 1 {
				t.Fatalf("request retried: %d %v", calls, err)
			}
			if tc.status == 401 && !errors.Is(err, ErrSignInRequired) {
				t.Fatal("401 is not typed")
			}
			if tc.status == 403 && !errors.Is(err, ErrScopeMissing) {
				t.Fatal("403 is not typed")
			}
		})
	}
}

func TestRetryBudgetDoesNotShortenLongProviderDelay(t *testing.T) {
	var calls int
	c, clock := controlled(t, fastPolicy(), transportFunc(func(*http.Request) (*http.Response, error) {
		calls++
		resp := answer(429, `secret`)
		resp.Header.Set("Retry-After", "120")
		return resp, nil
	}))
	_, err := managedAPI(t, c, "one").Devices(t.Context(), "private")
	var upstream *APIError
	if !errors.As(err, &upstream) || !errors.Is(err, ErrRateLimited) || upstream.RetryAfter != 2*time.Minute {
		t.Fatal("provider delay lost")
	}
	if calls != 1 || len(clock.waits) != 0 {
		t.Fatal("retried before provider's cooldown")
	}
	if _, err := managedAPI(t, c, "one").Devices(t.Context(), "private"); !errors.Is(err, ErrRateLimited) {
		t.Fatal("cooldown was not shared across calls")
	}
	if calls != 1 {
		t.Fatal("another call bypassed Retry-After")
	}
}

func TestRetryExhaustionReturnsLastStatusAfterFourAttempts(t *testing.T) {
	var calls atomic.Int32
	c, clock := controlled(t, fastPolicy(), transportFunc(func(*http.Request) (*http.Response, error) {
		calls.Add(1)
		return answer(504, "private response body"), nil
	}))
	_, err := managedAPI(t, c, "one").Devices(t.Context(), "private")
	var upstream *APIError
	if !errors.As(err, &upstream) || upstream.Status != 504 {
		t.Fatal("last upstream status lost")
	}
	if calls.Load() != 4 || len(clock.waits) != 3 {
		t.Fatal("retry attempts were not bounded")
	}
	if strings.Contains(err.Error(), "private") {
		t.Fatal("upstream body exposed")
	}
}

func TestNetworkFailureIsNotBlindlyRetriedOrExposed(t *testing.T) {
	var calls int
	c, _ := controlled(t, fastPolicy(), transportFunc(func(*http.Request) (*http.Response, error) {
		calls++
		return nil, context.DeadlineExceeded
	}))
	_, err := managedAPI(t, c, "one").GetRaw(t.Context(), "private", "/device-v2/devices/mine?secret=must-not-appear")
	if calls != 1 || !errors.Is(err, context.DeadlineExceeded) || strings.Contains(err.Error(), "must-not-appear") {
		t.Fatal("unsafe network retry or error disclosure")
	}
}
