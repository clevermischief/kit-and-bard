package yoto

import (
	"context"
	"math"
	"net/http"
	"time"
)

type bucket struct {
	tokens float64
	last   time.Time
}

func (b *bucket) refill(now time.Time, rate float64, burst int) {
	if now.After(b.last) {
		b.tokens = math.Min(float64(burst), b.tokens+now.Sub(b.last).Seconds()*rate)
		b.last = now
	}
}

func (b bucket) delay(rate float64) time.Duration {
	if b.tokens >= 1 {
		return 0
	}
	delay := math.Ceil((1 - b.tokens) / rate * float64(time.Second))
	if delay >= float64(math.MaxInt64) {
		return time.Duration(math.MaxInt64)
	}
	return time.Duration(delay)
}

type accountBudget struct {
	bucket   bucket
	failures int
	until    time.Time
	cooldown time.Time
	probing  bool
	epoch    uint64
}

type admission struct {
	epoch uint64
	probe bool
}

// DeferredError gives callers a safe delay without echoing URLs or credentials.
type DeferredError struct {
	RetryAfter time.Duration
	Circuit    bool
}

func (e *DeferredError) Error() string {
	if e.Circuit {
		return ErrCircuitOpen.Error()
	}
	return ErrRateLimited.Error()
}

func (e *DeferredError) Is(target error) bool {
	return (e.Circuit && target == ErrCircuitOpen) || (!e.Circuit && target == ErrRateLimited)
}

func (c *Controls) admit(ctx context.Context, account string) (admission, error) {
	for {
		if err := ctx.Err(); err != nil {
			return admission{}, err
		}
		c.mu.Lock()
		ticket, delay, err := c.admissionLocked(account, c.opts.Now())
		c.mu.Unlock()
		if err != nil || delay == 0 {
			return ticket, err
		}
		if err := c.wait(ctx, delay); err != nil {
			return admission{}, err
		}
	}
}

func (c *Controls) admissionLocked(account string, now time.Time) (admission, time.Duration, error) {
	a := c.accounts[account]
	if c.closed || c.root.Err() != nil {
		return admission{}, 0, context.Canceled
	}
	if now.Before(a.until) || a.probing {
		return admission{}, 0, &DeferredError{RetryAfter: max(0, a.until.Sub(now), a.cooldown.Sub(now)), Circuit: true}
	}
	p := c.opts.Policy
	a.bucket.refill(now, p.AccountRate, p.AccountBurst)
	c.instance.refill(now, p.InstanceRate, p.InstanceBurst)
	delay := max(a.bucket.delay(p.AccountRate), c.instance.delay(p.InstanceRate), a.cooldown.Sub(now))
	if delay > 0 {
		return admission{}, delay, nil
	}
	a.bucket.tokens--
	c.instance.tokens--
	probe := !a.until.IsZero()
	a.probing = probe
	return admission{a.epoch, probe}, 0, nil
}

func transient(status int) bool {
	return status == http.StatusTooManyRequests || status == http.StatusBadGateway ||
		status == http.StatusServiceUnavailable || status == http.StatusGatewayTimeout
}

func (c *Controls) observe(account string, ticket admission, delay time.Duration, failed bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	a := c.accounts[account]
	now := c.opts.Now()
	if delay > 0 {
		a.cooldown = maxTime(a.cooldown, now.Add(delay))
	}
	if a.epoch != ticket.epoch {
		return // A late success must not close a circuit opened by newer failures.
	}
	if !failed {
		a.failures, a.probing, a.until = 0, false, time.Time{}
		return
	}
	a.failures++
	if ticket.probe || a.failures >= c.opts.Policy.CircuitAfter {
		a.epoch++
		a.until = now.Add(c.opts.Policy.CircuitPause)
		a.probing = false
	}
}

// CircuitOpen reports whether account's circuit has opened and no call has
// succeeded since. It only reads: it never admits, probes or changes
// circuit state, so the health monitor cannot heal or trip a circuit.
func (c *Controls) CircuitOpen(account string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	a := c.accounts[account]
	return a != nil && !a.until.IsZero()
}

func maxTime(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

type budgetKey struct{ owner *Controls }

func (c *Controls) withBudget(ctx context.Context) (context.Context, context.CancelFunc) {
	if _, exists := ctx.Value(budgetKey{c}).(time.Time); exists {
		return context.WithCancel(ctx)
	}
	bounded, cancel := context.WithTimeout(ctx, c.opts.Policy.Budget)
	return context.WithValue(bounded, budgetKey{c}, c.opts.Now().Add(c.opts.Policy.Budget)), cancel
}

func (c *Controls) wait(ctx context.Context, delay time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if expiry, ok := ctx.Value(budgetKey{c}).(time.Time); ok && delay >= expiry.Sub(c.opts.Now()) {
		return &DeferredError{RetryAfter: delay}
	}
	if delay <= 0 {
		return nil
	}
	return c.opts.Wait(ctx, delay)
}
