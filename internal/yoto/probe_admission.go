package yoto

import (
	"context"
	"time"
)

// AdmitProbe shares the household and instance token buckets without touching
// REST circuit state: a successful TLS handshake cannot heal an API circuit.
// The caller must bound the subsequent unauthenticated network operation.
func (c *Controls) AdmitProbe(ctx context.Context, account string) error {
	// Register/validate the same bounded household key as other consumers.
	if _, err := c.Client(account); err != nil {
		return err
	}
	bounded, cancel := c.withBudget(ctx)
	defer cancel()
	stop := context.AfterFunc(c.root, cancel)
	defer stop()
	for {
		if err := bounded.Err(); err != nil {
			return err
		}
		c.mu.Lock()
		if c.closed {
			c.mu.Unlock()
			return context.Canceled
		}
		a := c.accounts[account]
		now, p := c.opts.Now(), c.opts.Policy
		a.bucket.refill(now, p.AccountRate, p.AccountBurst)
		c.instance.refill(now, p.InstanceRate, p.InstanceBurst)
		delay := max(a.bucket.delay(p.AccountRate), c.instance.delay(p.InstanceRate))
		if delay == time.Duration(0) {
			a.bucket.tokens--
			c.instance.tokens--
		}
		c.mu.Unlock()
		if delay == 0 {
			return nil
		}
		if err := c.wait(bounded, delay); err != nil {
			return err
		}
	}
}
