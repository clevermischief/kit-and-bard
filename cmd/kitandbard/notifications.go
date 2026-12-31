package main

import (
	"context"
	"crypto/rand"
	"strings"

	"kitandbard/internal/battery"
	"kitandbard/internal/i18n"
	"kitandbard/internal/notify"
	"kitandbard/internal/server"
	"kitandbard/internal/streams"
	"kitandbard/internal/vault"
	"kitandbard/internal/vault/credential"
)

// newNotifications builds household alerts. Channel secrets are sealed with the
// existing master key under their own additional data; the vault has already created it.
// Deliveries use the guarded client: home-network ntfy/Apprise servers are allowed,
// loopback, link-local and metadata addresses never are. Web Push needs the instance
// on https: its address is the contact the push services see, and its VAPID key is derived
// from the master key.
func newNotifications(ctx context.Context, opts runtimeOptions) (*notify.Service, error) {
	key, err := vault.LoadKey(ctx, opts.keyPath, false, rand.Reader)
	if err != nil {
		return nil, err
	}
	defer clear(key)
	sealer, err := credential.NewCipher(key)
	if err != nil {
		return nil, err
	}
	var pusher *notify.Pusher
	if strings.HasPrefix(opts.publicURL, "https://") {
		if pusher, err = notify.NewPusher(key, opts.publicURL); err != nil {
			return nil, err
		}
	}
	text, err := i18n.Load("en")
	if err != nil {
		return nil, err
	}
	return notify.New(ctx, notify.Options{Repository: opts.players.alerts, Client: streams.NewClient(true), Key: sealer,
		Random: rand.Reader, Now: opts.householdNow, Logger: opts.logger, Text: text, Pusher: pusher, History: batteryHistory(opts.players.batteryRead)})
}

// systemNotice forwards Status page notices as system alerts.
func systemNotice(alerts *notify.Service) func(string) {
	if alerts == nil {
		return nil
	}
	return alerts.NotifySystem
}

// playerBatteries is the published fleet's battery state for the charging nudge.
func playerBatteries(views []server.PlayerView) []notify.PlayerBattery {
	players := make([]notify.PlayerBattery, 0, len(views))
	for _, view := range views {
		players = append(players, notify.PlayerBattery{ID: view.ID, Name: view.Name, Online: view.Connection == "online", Battery: view.Battery, Charging: view.Charging})
	}
	return players
}

// batteryHistory reads the passive battery log (section 43) for the morning check. It
// returns nothing when logging is off, and the check then uses what it saw live.
func batteryHistory(log server.BatterySource) notify.BatteryHistory {
	return func(ctx context.Context, player string, from, to int64) ([]notify.Reading, error) {
		report, err := log.BatteryReport(ctx, battery.Filter{PlayerID: player, From: from, To: to, Now: to, HistoryCutoff: to})
		if err != nil {
			return nil, err
		}
		readings := make([]notify.Reading, 0, len(report.Samples))
		for _, sample := range report.Samples {
			readings = append(readings, notify.Reading{At: sample.At, Battery: sample.Battery, Charging: sample.Charging})
		}
		return readings, nil
	}
}
