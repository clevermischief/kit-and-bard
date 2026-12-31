package checkin

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/url"
	"regexp"
	"strings"
)

const (
	// DefaultEndpoint is the public auditable Cloudflare Worker check-in receiver.
	DefaultEndpoint = "https://checkin.kitandbard.com/v1/checkin"
	// WorkerRepoURL links parents directly to the public receiver source code.
	WorkerRepoURL = "https://github.com/clevermischief/kit-and-bard-checkin"
	// PreviewInstallIDPlaceholder is shown in the UI preview while check-ins are disabled
	// so parents can see the exact JSON structure before any random ID is generated.
	PreviewInstallIDPlaceholder = "(random UUID generated if you opt in)"
)

var (
	semverRe = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.-]{1,32})?$`)
	archRe   = regexp.MustCompile(`^[a-z0-9_-]{1,24}$`)
)

// Payload is the exact 5-field JSON body sent to the check-in receiver.
type Payload struct {
	InstallID  string            `json:"install_id"`
	Version    string            `json:"version"`
	Modules    map[string]string `json:"modules"`
	Arch       string            `json:"arch"`
	OriginMode string            `json:"origin_mode"`
}

// BuildPayload constructs the sanitized check-in payload.
func BuildPayload(installID, version string, moduleVersions map[string]string, arch, originMode string) Payload {
	mods := make(map[string]string, 2)
	for _, name := range []string{"players", "studio"} {
		if ver, ok := moduleVersions[name]; ok {
			mods[name] = NormalizeVersion(ver)
		}
	}
	if len(mods) == 0 {
		mods["players"] = NormalizeVersion(version)
	}
	return Payload{
		InstallID:  installID,
		Version:    NormalizeVersion(version),
		Modules:    mods,
		Arch:       NormalizeArch(arch),
		OriginMode: NormalizeOriginMode(originMode),
	}
}

// MarshalPayload formats a Payload deterministically so the UI preview, wire body,
// and saved last_payload_json are byte-for-byte identical.
func MarshalPayload(p Payload) ([]byte, error) {
	return json.MarshalIndent(p, "", "  ")
}

// NormalizeVersion strips a leading "v" and falls back to "0.0.0-dev" for non-release builds
// so local development builds never send commit hashes or fail receiver validation.
func NormalizeVersion(raw string) string {
	trimmed := strings.TrimPrefix(strings.TrimSpace(raw), "v")
	if semverRe.MatchString(trimmed) {
		return trimmed
	}
	return "0.0.0-dev"
}

// NormalizeArch ensures the CPU architecture matches the receiver's strict allowlist.
func NormalizeArch(raw string) string {
	cleaned := strings.ToLower(strings.TrimSpace(raw))
	if archRe.MatchString(cleaned) {
		return cleaned
	}
	return "unknown"
}

// NormalizeOriginMode restricts origin_mode to the three coarse categories.
func NormalizeOriginMode(raw string) string {
	switch raw {
	case "https", "lan_http", "loopback":
		return raw
	default:
		return "loopback"
	}
}

// ClassifyOriginMode maps PUBLIC_URL to a coarse, non-identifying origin mode.
func ClassifyOriginMode(publicURL string) string {
	u, err := url.Parse(strings.TrimSpace(publicURL))
	if err != nil || u.Host == "" {
		return "loopback"
	}
	if strings.EqualFold(u.Scheme, "https") {
		return "https"
	}
	host := u.Hostname()
	if strings.EqualFold(host, "localhost") {
		return "loopback"
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return "loopback"
	}
	return "lan_http"
}

// NewInstallID generates a random RFC 4122 UUIDv4 from r (crypto/rand.Reader in production).
// It never derives an ID from hostnames, MAC addresses, master keys, or Yoto accounts.
func NewInstallID(r io.Reader) (string, error) {
	var b [16]byte
	if _, err := io.ReadFull(r, b[:]); err != nil {
		return "", fmt.Errorf("generate install id: %w", err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}
