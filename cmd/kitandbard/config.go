package main

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"kitandbard/internal/auth"
	"kitandbard/internal/checkin"
	"kitandbard/internal/instanceexport"
	"kitandbard/internal/modules"
	"kitandbard/internal/server"
	"kitandbard/internal/vault"
	"kitandbard/internal/yoto"
)

type appConfig struct {
	modules     modules.Selection
	security    server.SecurityOptions
	mode        string
	keyPath     string
	oauth       yoto.OAuth // the Players app
	studioOAuth yoto.OAuth // the Studio app
	oauthEnv    yoto.OAuthEnvConfig
	historyDays int
	serverZone  *time.Location // TZ by name, so Settings can show it; time.Local otherwise
	sevenZip    string         // the 7-Zip program for encrypted backups, or ""
	// Studio files: STUDIO_MEDIA=off keeps none (a hosted Studio); on by default.
	// STUDIO_MEDIA_DIR puts them on their own volume; DATA_DIR/studio-media otherwise.
	media    bool
	mediaDir string
	// spoolDir holds originals and pieces copied from a connected service on their way to
	// Yoto; COPY_SPOOL_MB bounds the originals held at once (2048 by default).
	spoolDir   string
	spoolLimit int64
	// ffmpegPath is the FFmpeg program for Studio's server-side audio work:
	// FFMPEG_PATH, or ffmpeg on PATH.
	ffmpegPath string
	// checkinURL is the opt-in anonymous weekly check-in receiver,
	// or "" when explicitly disabled via CHECKIN_URL=off.
	checkinURL string
}

func readConfig(ctx context.Context, getenv func(string) string, dataDir string) (appConfig, error) {
	if err := ctx.Err(); err != nil {
		return appConfig{}, err
	}
	public := getenv("PUBLIC_URL")
	if public == "" {
		public = "http://localhost:8080"
	}
	u, err := url.Parse(public)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return appConfig{}, errors.New("PUBLIC_URL must be an HTTP(S) origin")
	}

	list := func(r rune) bool { return r == ',' || r == ' ' }
	hosts := strings.FieldsFunc(getenv("PUBLIC_HOSTS"), list)
	aliases := strings.FieldsFunc(getenv("PUBLIC_ALIASES"), list)
	proxies := strings.FieldsFunc(getenv("TRUSTED_PROXIES"), list)
	if len(hosts) == 0 {
		hosts = defaultHosts(ctx)
	}
	mode, err := resolveAuthMode(getenv, u, hosts, aliases)
	if err != nil {
		return appConfig{}, err
	}
	enabled, err := modules.Parse(getenv("APP_MODULES"))
	if err != nil {
		return appConfig{}, err
	}
	cfg := appConfig{security: server.SecurityOptions{PublicURL: public, PublicHosts: hosts, PublicAliases: aliases, TrustedProxies: proxies}, mode: mode, modules: enabled}
	if cfg.media, err = mediaSwitch(getenv("STUDIO_MEDIA")); err != nil {
		return appConfig{}, err
	}
	if cfg.mediaDir = getenv("STUDIO_MEDIA_DIR"); cfg.mediaDir == "" {
		cfg.mediaDir = filepath.Join(dataDir, "studio-media")
	}
	cfg.spoolDir, cfg.ffmpegPath = filepath.Join(dataDir, "copy-spool"), getenv("FFMPEG_PATH")
	if cfg.spoolLimit, err = spoolLimit(getenv("COPY_SPOOL_MB")); err != nil {
		return appConfig{}, err
	}
	if cfg.checkinURL, err = resolveCheckinURL(getenv("CHECKIN_URL")); err != nil {
		return appConfig{}, err
	}
	return providerConfig(cfg, u, getenv, dataDir)
}

func providerConfig(cfg appConfig, u *url.URL, getenv func(string) string, dataDir string) (appConfig, error) {
	days := 0
	if cfg.modules.Players() {
		var err error
		if days, err = historyRetentionDays(getenv("HISTORY_RETENTION_DAYS")); err != nil {
			return appConfig{}, err
		}
	}
	keyPath := getenv("MASTER_KEY_FILE")
	if keyPath == "" {
		keyPath = filepath.Join(dataDir, "master.key")
	}
	cfg.keyPath, cfg.historyDays = keyPath, days
	cfg.serverZone, cfg.sevenZip = time.Local, findSevenZip(getenv)
	if loc, err := time.LoadLocation(getenv("TZ")); getenv("TZ") != "" && err == nil {
		cfg.serverZone = loc
	}
	players, err := playersClientID(getenv)
	if err != nil {
		return appConfig{}, err
	}
	cfg.oauthEnv = yoto.OAuthEnvConfig{
		PublicURL:       u.String(),
		PlayersClientID: players,
		StudioClientID:  getenv("YOTO_STUDIO_CLIENT_ID"),
		RedirectURI:     getenv("YOTO_REDIRECT_URI"),
	}
	resolved, err := yoto.ResolveOAuth(cfg.oauthEnv, yoto.OAuthOverrides{})
	if err != nil {
		return appConfig{}, err
	}
	cfg.oauth = yoto.OAuth{ClientID: resolved.Players.ClientID, RedirectURI: resolved.Players.RedirectURI, Scope: yoto.ScopesPlayers, LoginBase: yoto.LoginBase}
	cfg.studioOAuth = yoto.OAuth{ClientID: resolved.Studio.ClientID, RedirectURI: resolved.Studio.RedirectURI, Scope: yoto.ScopesStudio, LoginBase: yoto.LoginBase}
	return cfg, nil
}

// playersClientID is YOTO_PLAYERS_CLIENT_ID, or YOTO_CLIENT_ID, its name from before
// the Players and Studio apps were separated. Two different values are refused.
func playersClientID(getenv func(string) string) (string, error) {
	current, legacy := getenv("YOTO_PLAYERS_CLIENT_ID"), getenv("YOTO_CLIENT_ID")
	if current != "" && legacy != "" && current != legacy {
		return "", errors.New("set YOTO_PLAYERS_CLIENT_ID only; YOTO_CLIENT_ID is its old name and differs")
	}
	if current != "" {
		return current, nil
	}
	return legacy, nil
}

func historyRetentionDays(raw string) (int, error) {
	if raw == "" {
		return 365, nil
	}
	days, err := strconv.Atoi(raw)
	if err != nil || days < 1 || days > 3650 {
		return 0, errors.New("HISTORY_RETENTION_DAYS must be between 1 and 3650")
	}
	return days, nil
}

func defaultHosts(ctx context.Context) []string {
	if ctx.Err() != nil {
		return nil
	}
	var hosts []string
	if name, err := os.Hostname(); err == nil {
		hosts = append(hosts, name)
	}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return hosts
	}
	for _, address := range addrs {
		if host := interfaceHostIP(address); host != "" {
			hosts = append(hosts, host)
		}
	}
	return hosts
}

func interfaceHostIP(address net.Addr) string {
	network, ok := address.(*net.IPNet)
	if !ok || !isLocalInterfaceIP(network.IP) {
		return ""
	}
	ip := network.IP.String()
	if strings.Contains(ip, ":") {
		return "[" + ip + "]"
	}
	return ip
}

func resolveAuthMode(getenv func(string) string, public *url.URL, hosts, aliases []string) (string, error) {
	mode, err := auth.NormalizeMode(getenv("AUTH_MODE"))
	if err != nil {
		return "", err
	}
	if mode == auth.ModeNone && isProductionEnv(getenv) {
		return "", errors.New("AUTH_MODE=none is refused when KB_ENV/APP_ENV/ENVIRONMENT is production; set AUTH_MODE=admin")
	}
	if mode == auth.ModeNone {
		allowLAN := isTruthyEnv(getenv("ALLOW_LAN_NO_AUTH"))
		if err := validateNoLoginNetwork(getenv("LISTEN_ADDR"), public, hosts, aliases, allowLAN); err != nil {
			return "", err
		}
	}
	return mode, nil
}

func isLocalInterfaceIP(ip net.IP) bool {
	return ip != nil && (ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast())
}

// validateNoLoginNetwork refuses public routable IP literals and (unless
// ALLOW_LAN_NO_AUTH=1 is explicitly set for split-horizon home DNS) public-looking
// hostnames in AUTH_MODE=none configuration. Loopback, private LAN IPs, single-label
// LAN hostnames, and RFC-6761/LAN suffixes (.local, .lan, .home, .home.arpa,
// .internal, .localhost, .test, .invalid, .example) remain permitted by default.
func validateNoLoginNetwork(listenAddr string, public *url.URL, hosts, aliases []string, allowLANHostname bool) error {
	if isPublicIPLiteral(hostFromAddr(listenAddr)) {
		return errors.New("AUTH_MODE=none refuses a public IP in LISTEN_ADDR; bind locally or set AUTH_MODE=admin")
	}
	if err := checkNoLoginHost("PUBLIC_URL", urlHost(public), allowLANHostname); err != nil {
		return err
	}
	for _, host := range hosts {
		if err := checkNoLoginHost("PUBLIC_HOSTS", hostFromAddr(host), allowLANHostname); err != nil {
			return err
		}
	}
	for _, raw := range aliases {
		if parsed, err := url.Parse(raw); err == nil {
			if err := checkNoLoginHost("PUBLIC_ALIASES", parsed.Hostname(), allowLANHostname); err != nil {
				return err
			}
		}
	}
	return nil
}

func urlHost(u *url.URL) string {
	if u == nil {
		return ""
	}
	return u.Hostname()
}

func checkNoLoginHost(field, host string, allowLANHostname bool) error {
	if isPublicIPLiteral(host) {
		return errors.New("AUTH_MODE=none refuses a public IP in " + field + "; set AUTH_MODE=admin")
	}
	if !allowLANHostname && isPublicHostname(host) {
		return errors.New("AUTH_MODE=none refuses a public hostname in " + field + "; set AUTH_MODE=admin or ALLOW_LAN_NO_AUTH=1 for split-horizon LAN DNS")
	}
	return nil
}

func isPublicHostname(raw string) bool {
	host := strings.ToLower(strings.TrimSuffix(strings.Trim(strings.TrimSpace(raw), "[]"), "."))
	if host == "" || host == "localhost" || net.ParseIP(host) != nil || !strings.Contains(host, ".") {
		return false
	}
	for _, suffix := range []string{".local", ".lan", ".home", ".home.arpa", ".internal", ".localhost", ".test", ".invalid", ".example"} {
		if strings.HasSuffix(host, suffix) {
			return false
		}
	}
	return true
}

func isTruthyEnv(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

func hostFromAddr(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if host, _, err := net.SplitHostPort(raw); err == nil {
		return host
	}
	return strings.Trim(raw, "[]")
}

func isPublicIPLiteral(host string) bool {
	ip := net.ParseIP(strings.Trim(strings.TrimSpace(host), "[]"))
	return ip != nil && !isLocalInterfaceIP(ip) && !ip.IsUnspecified()
}

func isProductionEnv(getenv func(string) string) bool {
	for _, key := range []string{"KB_ENV", "APP_ENV", "ENVIRONMENT"} {
		if strings.EqualFold(strings.TrimSpace(getenv(key)), "production") {
			return true
		}
	}
	return false
}

func makeAccounts(ctx context.Context, stores accountStores, cfg appConfig, logger *slog.Logger) (*server.AccountOptions, error) {
	opts := &server.AccountOptions{AuthMode: cfg.mode, Modules: cfg.modules, OAuth: cfg.oauth, StudioOAuth: cfg.studioOAuth,
		Now: time.Now, Random: rand.Reader, CheckStorage: stores.check,
		Support: server.SupportOptions{
			Version:        buildVersion(),
			License:        appLicense,
			SourceURL:      buildSourceURL(),
			SchemaVersions: stores.schemas,
			SevenZip:       cfg.sevenZip != "",
			StudioMedia:    cfg.modules.Studio() && cfg.media,
		}}
	if err := makeVaults(ctx, stores, cfg, opts, logger); err != nil {
		return nil, err
	}
	opts.Exports = instanceexport.New(stores.exports, time.Now, buildVersion())
	if cfg.mode == auth.ModeAdmin {
		local, code, err := auth.New(ctx, auth.Options{Users: stores.users, Sessions: stores.sessions, SessionAdmin: stores.sessionAdmin, Random: rand.Reader, Now: time.Now})
		if err != nil {
			return nil, err
		}
		opts.Local = local
		if code != "" {
			// Show the setup code only in the local startup log;
			// no password, OAuth token or master key is logged.
			logger.WarnContext(ctx, "Claim the first admin using this one-time setup code", "setup_code", code)
		}
	} else {
		logger.WarnContext(ctx, "No-login mode: anyone who can reach this instance can control it; never publish or port-forward it")
	}
	return opts, nil
}

// makeVaults opens one vault per enabled module's grant. Both grants are sealed
// with the same master key, which may be created only while neither holds a secret.
func makeVaults(ctx context.Context, stores accountStores, cfg appConfig, opts *server.AccountOptions, logger *slog.Logger) error {
	empty := true
	for _, repo := range []vault.Repository{stores.vault, stores.studioVault} {
		record, err := repo.Account(ctx)
		if err != nil {
			return err
		}
		empty = empty && len(record.RefreshCipher) == 0
	}
	key, err := vault.LoadKey(ctx, cfg.keyPath, !stores.existingKey && empty, rand.Reader)
	if err != nil {
		return err
	}
	defer clear(key)
	open := func(module string, repo vault.Repository, oauth yoto.OAuth) (*vault.Vault, error) {
		return vault.New(ctx, vault.Options{Repository: repo, OAuth: oauth, Key: key, Random: rand.Reader,
			ClientID: oauth.ClientID, Redirect: oauth.RedirectURI, Logger: logger.With("module", module),
			RefreshDelay: refreshDelay(opts)})
	}
	if cfg.modules.Players() {
		if opts.Vault, err = open("players", stores.vault, cfg.oauth); err != nil {
			return err
		}
	}
	if cfg.modules.Studio() {
		if opts.StudioVault, err = open("studio", stores.studioVault, cfg.studioOAuth); err != nil {
			return err
		}
	}
	return nil
}

// mediaSwitch reads STUDIO_MEDIA: on unless set to off.
func mediaSwitch(raw string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "on", "1", "true":
		return true, nil
	case "off", "0", "false":
		return false, nil
	}
	return false, errors.New("STUDIO_MEDIA must be on or off")
}

// spoolLimit reads COPY_SPOOL_MB: whole megabytes from 100 to 65536, or the default.
func spoolLimit(raw string) (int64, error) {
	if raw == "" {
		return 0, nil // studio.DefaultSpoolLimit
	}
	mb, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || mb < 100 || mb > 65536 {
		return 0, errors.New("COPY_SPOOL_MB must be whole megabytes from 100 to 65536")
	}
	return mb << 20, nil
}

// resolveCheckinURL parses CHECKIN_URL: empty uses the default public receiver (still off by default
// in SQLite until a parent opts in); "off"/"none"/"disabled" disables outbound check-ins entirely.
func resolveCheckinURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	switch strings.ToLower(trimmed) {
	case "":
		return checkin.DefaultEndpoint, nil
	case "off", "none", "disabled":
		return "", nil
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Host == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return "", errors.New("CHECKIN_URL must be off or a valid HTTP(S) URL")
	}
	return strings.TrimRight(u.String(), "/"), nil
}
