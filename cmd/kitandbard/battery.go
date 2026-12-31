package main

import (
	"context"
	"log/slog"
	"time"

	"kitandbard/internal/battery"
	"kitandbard/internal/history"
)

func newBattery(ctx context.Context, opts runtimeOptions, epoch string, listening *history.Service) (*battery.Service, error) {
	collector, err := battery.New(ctx, battery.Options{Repository: opts.players.battery, Now: time.Now, Epoch: epoch, Logger: opts.logger,
		HistoryDays: func() int { return listening.Retention().Days }})
	if err != nil {
		return nil, err
	}
	opts.accounts.BatteryCollector, opts.accounts.Battery = collector, opts.players.batteryRead
	return collector, nil
}

func (p playerRuntime) flushBattery(ctx context.Context, logger *slog.Logger) {
	if p.battery != nil {
		if err := p.battery.Flush(ctx); err != nil {
			logger.ErrorContext(ctx, "cannot save final battery observations")
		}
	}
}
