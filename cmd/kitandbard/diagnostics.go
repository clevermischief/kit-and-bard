package main

import (
	"context"
	"net"
	"net/url"
	"time"

	"kitandbard/internal/diagnostics"
	"kitandbard/internal/yoto"
)

func newDiagnostics(ctx context.Context, opts runtimeOptions) (*diagnostics.Service, error) {
	broker, err := url.Parse(yoto.BrokerURL)
	if err != nil {
		return nil, err
	}
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	resolver := &net.Resolver{PreferGo: true}
	network := diagnostics.Network{Lookup: resolver.LookupIPAddr, Dial: dialer.DialContext,
		Admit: func(ctx context.Context) error { return opts.controls.AdmitProbe(ctx, "default") }}
	// Only verified public service/artwork origins are checked. Audio download
	// destinations are not yet established; never extract or probe signed URLs.
	return diagnostics.New(ctx, diagnostics.Options{Repository: opts.players.diagnostics, Now: opts.householdNow,
		Jitter: outboundJitter, Logger: opts.logger, Probe: network.Probe, Notice: systemNotice(opts.notifications),
		// One HTTPS request per round to Cloudflare's resolver address.
		Address: network.Address, AddressHost: diagnostics.AddressHost,
		Targets: []diagnostics.Target{
			{Kind: "broker", Host: broker.Hostname()},
			{Kind: "api", Host: "api.yotoplay.com"},
			{Kind: "authentication", Host: "login.yotoplay.com"},
			{Kind: "artwork", Host: "card-content.yotoplay.com"},
			{Kind: "artwork", Host: "cdn.yoto.io"},
			{Kind: "icons", Host: "media-secure-v2.api.yotoplay.com"},
		}})
}

func (opts runtimeOptions) householdNow() time.Time { return time.Now().In(opts.zone.Location()) }
