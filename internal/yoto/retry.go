package yoto

import (
	"context"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// retryAfter accepts HTTP dates and nonnegative decimal seconds (RFC 9110 §10.2.3).
// Huge integer delays saturate rather than overflowing into an immediate retry.
func retryAfter(value string, now time.Time) (time.Duration, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, false
	}
	digits := true
	for _, r := range value {
		if r < '0' || r > '9' {
			digits = false
			break
		}
	}
	if digits {
		n, err := strconv.ParseUint(value, 10, 64)
		if err != nil || n > uint64(math.MaxInt64/int64(time.Second)) {
			return time.Duration(math.MaxInt64), true
		}
		return time.Duration(n) * time.Second, true
	}
	at, err := http.ParseTime(value)
	if err != nil {
		return 0, false
	}
	return max(0, at.Sub(now)), true
}

func safeRead(method, path string) bool {
	if method != http.MethodGet {
		return false
	}
	u, err := url.ParseRequestURI(path)
	if err != nil {
		return false
	}
	p := u.Path
	if p == "/device-v2/devices/mine" || p == "/card/family/library" || p == "/media/displayIcons/user/yoto" {
		return true
	}
	parts := strings.Split(p, "/")
	switch len(parts) {
	case 3:
		return parts[1] == "card" && parts[2] != ""
	case 4:
		return parts[1] == "device-v2" && parts[2] != "" && parts[3] == "config"
	case 5:
		return parts[1] == "media" && parts[2] == "upload" && parts[3] != "" && parts[4] == "transcoded"
	default:
		return false
	}
}

func shareable(path string) bool {
	u, err := url.ParseRequestURI(path)
	if err != nil || u.RawQuery != "" {
		return false
	}
	parts := strings.Split(u.Path, "/")
	return u.Path == "/media/displayIcons/user/yoto" || (len(parts) == 3 && parts[1] == "card" && parts[2] != "")
}

func pathLabel(path string) string {
	u, err := url.ParseRequestURI(path)
	if err != nil {
		return "[invalid path]"
	}
	return u.EscapedPath() // Never put query values in errors or logs.
}

func (a API) readWithRetry(ctx context.Context, token string, ar apiRequest) ([]byte, error) {
	var raw []byte
	var err error
	for attempt := 0; attempt < a.controls.opts.Policy.Attempts; attempt++ {
		var status int
		var delay time.Duration
		raw, status, delay, err = a.once(ctx, token, ar)
		if err == nil || !transient(status) || !safeRead(ar.method, ar.path) || attempt+1 == a.controls.opts.Policy.Attempts {
			return raw, err
		}
		// Retry-After is a floor, never shortened to fit a caller's budget.
		capDelay := min(500*time.Millisecond*time.Duration(1<<attempt), 30*time.Second)
		jitter := max(0, min(a.controls.opts.Jitter(capDelay), capDelay))
		if waitErr := a.controls.wait(ctx, max(delay, jitter)); waitErr != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, err // Preserve the provider's status when its delay cannot fit.
		}
	}
	return raw, err
}
