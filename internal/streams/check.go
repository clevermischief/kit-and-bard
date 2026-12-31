package streams

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"

	"kitandbard/internal/yoto"
)

// MaxProbeBytes matches the legacy checker's MAX_PROBE_BYTES.
const MaxProbeBytes = 4096

// Result is one server-side check. Target is the audio address after any
// playlist; it stays on the server except for the parent's Listen request.
type Result struct {
	Status     string // up, down, not_audio, unsupported
	Reason     string // timeout, dns, unreachable, tls, blocked, http_status, not_audio, playlist, hls, format, invalid
	Format     string // mp3, aac, or the unsupported kind
	HTTPStatus int
	ICY        bool
	HeadFailed bool
	Playlist   bool
	Target     string
}

// Check fetches the address as the player does: HEAD, then a short GET,
// within ten seconds, following at most one playlist to its first entry.
func Check(ctx context.Context, client *http.Client, raw string) Result {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if yoto.WebAddress(raw) == "" {
		return Result{Status: "down", Reason: "invalid"}
	}
	client = SourceClient(client, raw)
	result := probe(ctx, client, raw)
	if !result.Playlist || result.Status != "" {
		return result
	}
	next := probe(ctx, client, result.Target)
	if next.Playlist {
		return Result{Status: "unsupported", Reason: "playlist", Playlist: true}
	}
	next.Playlist = true
	return next
}

func probe(ctx context.Context, client *http.Client, raw string) Result {
	result := Result{}
	head, _, err := fetch(ctx, client, http.MethodHead, raw)
	if head != nil {
		_ = head.Body.Close()
	}
	result.HeadFailed = err != nil || head.StatusCode >= 400
	response, final, err := fetch(ctx, client, http.MethodGet, raw)
	if err != nil {
		return failure(result, err)
	}
	defer func() { _ = response.Body.Close() }()
	result.ICY = response.Header.Get("icy-name") != "" || response.Header.Get("icy-metaint") != "" || response.Header.Get("icy-br") != ""
	if response.StatusCode != http.StatusOK && response.StatusCode != http.StatusPartialContent {
		result.Status, result.Reason, result.HTTPStatus = "down", "http_status", response.StatusCode
		return result
	}
	body, _ := io.ReadAll(io.LimitReader(response.Body, MaxProbeBytes))
	result.Target = final
	return classify(result, response.Header.Get("Content-Type"), final, body)
}

func classify(result Result, contentType, final string, body []byte) Result {
	kind, _, _ := mime.ParseMediaType(contentType)
	kind = strings.ToLower(kind)
	if format := audioFormat(kind); format != "" {
		result.Status, result.Format = "up", format
		return result
	}
	if bytes.Contains(body, []byte("#EXT-X-")) {
		result.Status, result.Reason, result.Format = "unsupported", "hls", "hls"
		return result
	}
	if looksLikePlaylist(kind, final, body) {
		target := yoto.WebAddress(PlaylistTarget(body, final))
		if target == "" {
			result.Status, result.Reason = "not_audio", "playlist"
			return result
		}
		result.Playlist, result.Target = true, target
		return result
	}
	if format := sniffAudio(body); format != "" {
		result.Status, result.Format = "up", format
		return result
	}
	if strings.HasPrefix(kind, "audio/") {
		result.Status, result.Reason, result.Format = "unsupported", "format", strings.TrimPrefix(kind, "audio/")
		return result
	}
	result.Status, result.Reason = "not_audio", "not_audio"
	return result
}

func looksLikePlaylist(kind, final string, body []byte) bool {
	start := bytes.ToLower(bytes.TrimSpace(body))
	return playlistKind(kind) || playlistPath(final) || bytes.HasPrefix(start, []byte("#extm3u")) || bytes.HasPrefix(start, []byte("[playlist]"))
}

func fetch(ctx context.Context, client *http.Client, method, raw string) (*http.Response, string, error) {
	for range 4 {
		request, err := http.NewRequestWithContext(ctx, method, raw, nil)
		if err != nil {
			return nil, "", err
		}
		request.Header.Set("User-Agent", UserAgent)
		request.Header.Set("Icy-MetaData", "1")
		response, err := client.Do(request)
		if err != nil {
			return nil, "", err
		}
		location := response.Header.Get("Location")
		if response.StatusCode < 300 || response.StatusCode >= 400 || location == "" {
			return response, raw, nil
		}
		_ = response.Body.Close()
		base, _ := url.Parse(raw)
		next, err := base.Parse(location)
		if err != nil || yoto.WebAddress(next.String()) == "" {
			return nil, "", errors.New("invalid redirect")
		}
		raw = next.String()
	}
	return nil, "", errors.New("too many redirects")
}

func failure(result Result, err error) Result {
	result.Status = "down"
	var dns *net.DNSError
	var certificate *tls.CertificateVerificationError
	var unknown x509.UnknownAuthorityError
	var hostname x509.HostnameError
	switch {
	case errors.Is(err, errBlocked):
		result.Reason = "blocked"
	case errors.Is(err, context.DeadlineExceeded) || isTimeout(err):
		result.Reason = "timeout"
	case errors.As(err, &dns):
		result.Reason = "dns"
	case errors.As(err, &certificate), errors.As(err, &unknown), errors.As(err, &hostname):
		result.Reason = "tls"
	default:
		result.Reason = "unreachable"
	}
	return result
}

func isTimeout(err error) bool {
	var timeout interface{ Timeout() bool }
	return errors.As(err, &timeout) && timeout.Timeout()
}

func audioFormat(kind string) string {
	switch kind {
	case "audio/mpeg", "audio/mp3", "audio/mpeg3", "audio/x-mpeg":
		return "mp3"
	case "audio/aac", "audio/aacp", "audio/x-aac":
		return "aac"
	default:
		return ""
	}
}

func playlistKind(kind string) bool {
	switch kind {
	case "audio/x-mpegurl", "application/vnd.apple.mpegurl", "audio/mpegurl", "application/x-mpegurl",
		"audio/x-scpls", "application/pls+xml", "text/plain", "text/uri-list":
		return true
	default:
		return false
	}
}

func playlistPath(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	path := strings.ToLower(u.Path)
	return strings.HasSuffix(path, ".m3u") || strings.HasSuffix(path, ".m3u8") || strings.HasSuffix(path, ".pls")
}

// sniffAudio recognises an MP3 (ID3 tag or MPEG frame) or ADTS AAC start.
func sniffAudio(body []byte) string {
	if bytes.HasPrefix(body, []byte("ID3")) {
		return "mp3"
	}
	if len(body) < 2 || body[0] != 0xFF {
		return ""
	}
	if body[1]&0xF6 == 0xF0 {
		return "aac"
	}
	if body[1]&0xE0 == 0xE0 && body[1]&0x06 != 0 {
		return "mp3"
	}
	return ""
}

// PlaylistTarget is the first stream address in an .m3u or .pls playlist.
func PlaylistTarget(body []byte, base string) string {
	text := strings.TrimLeftFunc(strings.TrimPrefix(string(body), string(rune(0xFEFF))), unicode.IsSpace)
	lower := strings.ToLower(text)
	if strings.HasPrefix(lower, "[playlist]") || strings.Contains(lower, "file1=") {
		return plsTarget(text)
	}
	return m3uTarget(text, base)
}

func m3uTarget(text, base string) string {
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "http://") || strings.HasPrefix(line, "https://") {
			return line
		}
		if strings.HasPrefix(text, "#EXTM3U") && !strings.Contains(line, " ") {
			return relativeEntry(base, line)
		}
		return ""
	}
	return ""
}

// relativeEntry resolves an M3U entry relative to the playlist's own address.
func relativeEntry(base, entry string) string {
	root, err := url.Parse(base)
	if err != nil {
		return ""
	}
	next, err := root.Parse(entry)
	if err != nil {
		return ""
	}
	return next.String()
}

func plsTarget(text string) string {
	for line := range strings.Lines(text) {
		key, value, _ := strings.Cut(line, "=")
		value = strings.TrimSpace(value)
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(key)), "file") && (strings.HasPrefix(value, "http://") || strings.HasPrefix(value, "https://")) {
			return value
		}
	}
	return ""
}
