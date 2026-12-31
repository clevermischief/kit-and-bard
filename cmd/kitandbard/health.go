package main

import (
	"context"
	"log/slog"
	"time"

	"kitandbard/internal/health"
	"kitandbard/internal/server"
	"kitandbard/internal/vault"
)

// newHealth builds the connection-notice monitor. It reads only local
// state; every probe it wants goes through the diagnostics worker's floor.
func newHealth(f featureComposition, logger *slog.Logger) (*health.Service, error) {
	diag := f.players.diagnostics
	opts := health.Options{Now: time.Now, Logger: logger, Evidence: healthEvidence(f)}
	if diag != nil {
		opts.Request = diag.RequestEarly
	}
	if f.events != nil {
		events := f.events
		opts.Publish = func(v health.Verdict) { events.PublishHealth(server.NewHealthReport(v, diag)) }
	}
	return health.New(opts)
}

func healthEvidence(f featureComposition) func(context.Context) health.Evidence {
	accounts, events, pool, diag, outbound := f.accounts, f.events, f.players.pool, f.players.diagnostics, f.outbound
	return func(ctx context.Context) health.Evidence {
		// Players and Studio sign in through the same "default" outbound account.
		e := health.Evidence{CircuitOpen: outbound.CircuitOpen("default")}
		if accounts.Modules.Players() {
			e.Players = grantState(ctx, accounts.Vault)
		}
		if accounts.Modules.Studio() {
			e.Studio = grantState(ctx, accounts.StudioVault)
		}
		if events != nil {
			e.Fleet = fleetOf(events.Current())
		}
		if pool != nil {
			e.DiscoveryFailing = pool.DiscoveryFailing()
		}
		if diag != nil {
			e.Round = health.RoundFrom(diag.Current())
		}
		return e
	}
}

func grantState(ctx context.Context, v *vault.Vault) string {
	if v == nil {
		return ""
	}
	status, err := v.Inspect(ctx)
	if err != nil {
		return "unavailable"
	}
	return status
}

func fleetOf(list server.PlayerList) health.Fleet {
	fleet := health.Fleet{Ready: list.Status == "ready", Players: len(list.Players)}
	for _, player := range list.Players {
		if player.MQTTSession == "connected" {
			fleet.Connected++
		}
	}
	return fleet
}

// Diagnostics is wired after both vaults and before workers start. Studio-only
// instances have no diagnostics worker and still guard the refresh body.
func refreshDelay(accounts *server.AccountOptions) func(time.Time) time.Duration {
	return func(now time.Time) time.Duration {
		if accounts.Diagnostics == nil {
			return 0
		}
		return health.RoundFrom(accounts.Diagnostics.Current()).RefreshDelay(now)
	}
}
