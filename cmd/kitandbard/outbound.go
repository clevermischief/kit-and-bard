package main

import (
	"context"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"strconv"
	"time"

	"kitandbard/internal/yoto"
)

func outboundPolicy(getenv func(string) string) (yoto.Policy, error) {
	p := yoto.DefaultPolicy()
	for _, rate := range []struct {
		name  string
		value *float64
	}{
		{"YOTO_ACCOUNT_RPS", &p.AccountRate}, {"YOTO_INSTANCE_RPS", &p.InstanceRate},
	} {
		if raw := getenv(rate.name); raw != "" {
			value, err := strconv.ParseFloat(raw, 64)
			if err != nil {
				return p, fmt.Errorf("%s must be a positive rate", rate.name)
			}
			*rate.value = value
		}
	}
	for _, burst := range []struct {
		name  string
		value *int
	}{
		{"YOTO_ACCOUNT_BURST", &p.AccountBurst}, {"YOTO_INSTANCE_BURST", &p.InstanceBurst},
	} {
		if raw := getenv(burst.name); raw != "" {
			value, err := strconv.Atoi(raw)
			if err != nil {
				return p, fmt.Errorf("%s must be a positive integer", burst.name)
			}
			*burst.value = value
		}
	}
	return p, nil // NewControls also rejects nonfinite rates and out-of-range values.
}

func newOutbound(ctx context.Context, policy yoto.Policy, logger *slog.Logger) (*yoto.Controls, error) {
	return yoto.NewControls(ctx, yoto.ControlOptions{Policy: policy, Now: time.Now,
		Wait: waitOutbound, Jitter: outboundJitter, Logger: logger})
}

func outboundJitter(capDelay time.Duration) time.Duration {
	if capDelay <= 0 {
		return 0
	}
	return time.Duration(rand.Int64N(int64(capDelay) + 1)) //nolint:gosec // non-cryptographic retry backoff jitter
}

func waitOutbound(ctx context.Context, delay time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
