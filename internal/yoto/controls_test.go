package yoto

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"math"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

type policyClock struct {
	mu    sync.Mutex
	now   time.Time
	waits []time.Duration
}

func (c *policyClock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.now }

func (c *policyClock) Wait(ctx context.Context, delay time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(delay)
	c.waits = append(c.waits, delay)
	return nil
}

func (c *policyClock) advance(delay time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(delay)
	c.mu.Unlock()
}

func fastPolicy() Policy {
	p := DefaultPolicy()
	p.AccountRate, p.InstanceRate = 1000, 1000
	p.AccountBurst, p.InstanceBurst = 1000, 1000
	return p
}

func controlled(t *testing.T, policy Policy, transport http.RoundTripper) (*Controls, *policyClock) {
	t.Helper()
	clock := &policyClock{now: time.Unix(1800000000, 0)}
	c, err := NewControls(t.Context(), ControlOptions{Policy: policy, Now: clock.Now, Wait: clock.Wait,
		Jitter: func(capDelay time.Duration) time.Duration { return capDelay },
		Logger: slog.New(slog.DiscardHandler), Transport: transport})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if err := c.Close(ctx); err != nil {
			t.Error(err)
		}
	})
	return c, clock
}

func answer(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}

func managedAPI(t *testing.T, c *Controls, account string) API {
	t.Helper()
	a, err := c.API(account, "http://upstream.test")
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestAccountAndInstanceBudgetsChargeOnlyAdmittedAttempts(t *testing.T) {
	c, clock := controlled(t, DefaultPolicy(), transportFunc(func(*http.Request) (*http.Response, error) { return answer(200, `{}`), nil }))
	_, _ = c.Client("one")
	_, _ = c.Client("two")
	// Exhaust only the first account's burst. Global tokens must not be spent
	// repeatedly while a caller waits for an account token to refill.
	for i := 0; i < 5; i++ {
		if _, err := c.admit(t.Context(), "one"); err != nil {
			t.Fatal(err)
		}
	}
	if len(clock.waits) != 1 || clock.waits[0] != 500*time.Millisecond {
		t.Fatalf("account waits: %v", clock.waits)
	}
	for i := 0; i < 4; i++ {
		if _, err := c.admit(t.Context(), "two"); err != nil {
			t.Fatal(err)
		}
	}
	if c.instance.tokens != 1 {
		t.Fatalf("instance tokens consumed while waiting: %v", c.instance.tokens)
	}

	p := fastPolicy()
	p.InstanceRate, p.InstanceBurst = 1, 1
	global, timekeeper := controlled(t, p, nil)
	_, _ = global.Client("one")
	_, _ = global.Client("two")
	if _, err := global.admit(t.Context(), "one"); err != nil {
		t.Fatal(err)
	}
	if _, err := global.admit(t.Context(), "two"); err != nil {
		t.Fatal(err)
	}
	if len(timekeeper.waits) != 1 || timekeeper.waits[0] != time.Second {
		t.Fatalf("instance budget bypassed: %v", timekeeper.waits)
	}
}

func TestExtremeRatesAndBackwardsClockCannotBypassAdmission(t *testing.T) {
	b := bucket{last: time.Unix(1800000000, 0)}
	if b.delay(math.SmallestNonzeroFloat64) <= 0 {
		t.Fatal("tiny rate overflowed into admission")
	}
	b.refill(b.last.Add(-time.Hour), 2, 4)
	if b.tokens != 0 {
		t.Fatal("backward clock refilled tokens")
	}
	p := DefaultPolicy()
	p.AccountRate = math.NaN()
	if _, err := NewControls(t.Context(), ControlOptions{Policy: p}); err == nil {
		t.Fatal("NaN rate accepted")
	}
}

func TestAdmissionCancellationDoesNotSpendTokensOrStartTransport(t *testing.T) {
	var sent int
	c, _ := controlled(t, DefaultPolicy(), transportFunc(func(*http.Request) (*http.Response, error) { sent++; return answer(200, `{}`), nil }))
	client, err := c.Client("one")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", "http://upstream.test/device-v2/devices/mine", nil)
	resp, requestErr := client.Do(req)
	if resp != nil {
		defer func() { _ = resp.Body.Close() }()
	}
	if !errors.Is(requestErr, context.Canceled) {
		t.Fatal("cancellation not preserved")
	}
	if sent != 0 || c.accounts["one"].bucket.tokens != 4 {
		t.Fatal("canceled admission spent capacity")
	}
}
