package main

import (
	"context"
	"strings"
	"time"

	"kitandbard/internal/history"
	"kitandbard/internal/listeners"
	"kitandbard/internal/listenreport"
	"kitandbard/internal/server"
	"kitandbard/internal/services"
)

// newListeningReports builds the reporter that tells a connected service its copied cards
// were heard. It needs the Studio module's connected services and store, the library
// of saved cards and Activity with Who listened; without any of them nothing is reported.
// Each service's settings decide whether anything is sent.
func newListeningReports(opts runtimeOptions, history server.HistoryReportSource) *listenreport.Reporter {
	sender, ok := opts.accounts.Services.(*services.Service)
	var missing []string
	for _, part := range []struct {
		name    string
		present bool
	}{{"connected services", ok}, {"studio store", opts.studio != nil}, {"library", opts.collection != nil},
		{"who listened", opts.accounts.Heard != nil}, {"listener profiles", opts.accounts.Listeners != nil}, {"activity", history != nil}} {
		if !part.present {
			missing = append(missing, part.name)
		}
	}
	if len(missing) > 0 {
		opts.logger.Info("listening reports: unavailable", "missing", strings.Join(missing, ", "))
		return nil
	}
	reports, err := listenreport.New(listenreport.Options{Store: opts.studio, Copies: opts.studio, Cards: opts.collection, Sender: sender,
		Activity: activity{history: history, heard: opts.accounts.Heard, profiles: opts.accounts.Listeners}, Now: time.Now, Logger: opts.logger})
	if err != nil {
		opts.logger.Error("listening reports unavailable", "err", err)
		return nil
	}
	return reports
}

// activity is Who listened as the reporter reads it.
type activity struct {
	history  server.HistoryReportSource
	heard    server.HeardSource
	profiles server.ListenerSource
}

func (a activity) HistoryReport(ctx context.Context, f history.Filter) ([]history.Entry, error) {
	return a.history.HistoryReport(ctx, f)
}

func (a activity) HeardBetween(ctx context.Context, from, to time.Time) ([]listeners.Heard, error) {
	return a.heard.HeardBetween(ctx, from, to)
}

func (a activity) Overview(ctx context.Context) (listeners.Overview, error) {
	return a.profiles.Overview(ctx)
}
