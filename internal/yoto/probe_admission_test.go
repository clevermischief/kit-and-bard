package yoto

import (
	"context"
	"testing"
	"time"
)

func TestIndependentProbesShareBucketsWithoutHealingAPICircuit(t *testing.T) {
	policy := fastPolicy()
	policy.AccountBurst = 1
	policy.InstanceBurst = 1
	c, clock := controlled(t, policy, nil)
	if _, err := c.Client("default"); err != nil {
		t.Fatal(err)
	}
	c.mu.Lock()
	c.accounts["default"].until = clock.Now().Add(time.Minute)
	c.accounts["default"].failures = 5
	c.mu.Unlock()
	if err := c.AdmitProbe(t.Context(), "default"); err != nil {
		t.Fatal(err)
	}
	if err := c.AdmitProbe(t.Context(), "default"); err != nil {
		t.Fatal(err)
	}
	c.mu.Lock()
	until, failures, remaining := c.accounts["default"].until, c.accounts["default"].failures, c.instance.tokens
	c.mu.Unlock()
	if until.IsZero() || failures != 5 || remaining != 0 {
		t.Fatal("probe bypassed budgets or healed API circuit")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := c.AdmitProbe(ctx, "default"); err == nil {
		t.Fatal("cancellation ignored")
	}
}
