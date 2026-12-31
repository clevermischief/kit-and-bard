// Package diagnostics owns bounded server-path reachability checks. It never
// receives tokens, card URLs, player commands or an MQTT dialer.
package diagnostics

import (
	"errors"
	"net/netip"
)

// Config is household metadata, stored using the existing settings repository.
type Config struct {
	Enabled         bool     `json:"enabled"`
	IntervalMinutes int      `json:"interval_minutes"`
	Resolvers       []string `json:"resolvers"`
	Notices         bool     `json:"notices"`
	QuietStart      int      `json:"quiet_start"`
	QuietEnd        int      `json:"quiet_end"`
	// Away says how the household reaches the dashboard away from home:
	// AwayHome or AwayVPN. It only changes connection-notice wording. A
	// configuration saved before the away setting was added has none and reads as AwayHome.
	Away string `json:"away"`
}

const (
	AwayHome = "home"
	AwayVPN  = "vpn"
)

func DefaultConfig() Config {
	return Config{Enabled: true, IntervalMinutes: 15, Resolvers: []string{"1.1.1.1", "8.8.8.8", "9.9.9.9"}, Away: AwayHome}
}

// ValidAway accepts the two wordings, and "" for a configuration saved before the away setting was added.
func ValidAway(away string) bool {
	return away == "" || away == AwayHome || away == AwayVPN
}

func (c Config) normalized() Config {
	if c.Away == "" {
		c.Away = AwayHome
	}
	return c
}

func (c Config) Validate() error {
	if c.IntervalMinutes < 5 || c.IntervalMinutes > 1440 || len(c.Resolvers) < 1 || len(c.Resolvers) > 4 || c.QuietStart < 0 || c.QuietStart > 23 || c.QuietEnd < 0 || c.QuietEnd > 23 || !ValidAway(c.Away) {
		return errors.New("invalid diagnostics configuration")
	}
	seen := make(map[string]bool)
	for _, raw := range c.Resolvers {
		ip, err := netip.ParseAddr(raw)
		if err != nil || !PublicIP(ip) || ip.String() != raw || seen[raw] {
			return errors.New("resolvers require unique public IP addresses")
		}
		seen[raw] = true
	}
	return nil
}

// PublicIP rejects private, special-use, documentation and metadata ranges.
func PublicIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if ip.Is6() && !netip.MustParsePrefix("2000::/3").Contains(ip) {
		return false
	}
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
		return false
	}
	for _, raw := range []string{"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4", "2001::/23", "2001:db8::/32", "2002::/16"} {
		if netip.MustParsePrefix(raw).Contains(ip) {
			return false
		}
	}
	return true
}

type Target struct {
	Kind string `json:"kind"`
	Host string `json:"host"`
}

type Result struct {
	Kind          string `json:"kind"`
	Host          string `json:"host"`
	Status        string `json:"status"`
	CheckedAt     int64  `json:"checked_at"`
	LastSuccessAt int64  `json:"last_success_at"`
	LatencyMS     int64  `json:"latency_ms"`
}

type Report struct {
	Config      Config   `json:"config"`
	Results     []Result `json:"results"`
	Running     bool     `json:"running"`
	NextCheckAt int64    `json:"next_check_at"`
	ManualAfter int64    `json:"manual_after"`
	Notice      string   `json:"notice"`
	NoticeAt    int64    `json:"notice_at"`
	// Address is the household's public address as the address check last saw
	// it, "" when unknown. It lives in memory only: never logged, stored
	// or exported. AddressChangedAt is when it last changed during this run.
	Address          string `json:"address"`
	AddressChangedAt int64  `json:"address_changed_at"`
}
