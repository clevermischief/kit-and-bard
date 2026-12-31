// Package webfile fetches one audio file a parent named by its web address, so Studio can
// keep it in Studio files. The address is the parent's explicit request for one
// file. The client it is given checks every connection after DNS resolution
// (internal/streams); this package checks each address and redirect, sends no cookie, key
// or referrer, and bounds what it reads.
package webfile

import (
	"bufio"
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"path"
	"strings"
	"sync/atomic"
	"time"
	"unicode"

	"kitandbard/internal/streams"
)

// UserAgent names the fetch to the site.
const UserAgent = "Mozilla/5.0 (KitAndBard File Fetch)"

const (
	maxAddress   = 2048
	maxRedirects = 5
	sniffBytes   = 512
)

var (
	// ErrInvalid is an address no file is fetched from: not https (or http on the home
	// network), with a name and password in it, or not an address at all.
	ErrInvalid = errors.New("not an address a file can be fetched from")
	// ErrBlocked is an address that leads to this server itself or to another place the
	// server never calls.
	ErrBlocked = errors.New("destination not allowed")
	// ErrRefused is a site that answered with anything but the file.
	ErrRefused = errors.New("the site did not send the file")
	// ErrNotAudio is an answer that is a page or another kind of file.
	ErrNotAudio = errors.New("not an audio file")
	// ErrStream is a live stream, which is not a file and never ends.
	ErrStream = errors.New("a live stream, not a file")
	// ErrTooBig is a file bigger than the caller takes.
	ErrTooBig = errors.New("the file is too big")
	// ErrStalled is a site that stopped sending.
	ErrStalled = errors.New("the site stopped sending")
	// ErrFailed is a site that could not be reached.
	ErrFailed = errors.New("the site could not be reached")
)

// Options are what a fetch needs.
type Options struct {
	// Client makes the requests. It must not follow redirects itself, and its dialler must
	// refuse the places a server never calls (streams.NewClient).
	Client *http.Client
	// MaxBytes is the biggest file taken.
	MaxBytes int64
	// Stall is the longest wait for the next bytes of the file.
	Stall time.Duration
	// Allow says whether an address may be asked: Address, unless a test gives its own.
	Allow func(u *url.URL) bool
}

// File is a file as its site sends it. Body gives at most MaxBytes and fails with ErrTooBig
// past that, and with ErrStalled when the site stops sending. The caller closes it.
type File struct {
	Name        string // the file's name, from the site or the end of the address
	ContentType string // an audio type Studio files takes
	Size        int64  // as the site states it, or -1
	Body        io.ReadCloser
}

// Address reports whether a file may be fetched from u: https anywhere, plain http only on
// the home network, a host, and no name or password.
func Address(u *url.URL) bool {
	if u == nil || u.Hostname() == "" || u.User != nil || u.Opaque != "" {
		return false
	}
	return u.Scheme == "https" || (u.Scheme == "http" && streams.HomeNetwork(u.Hostname()))
}

// Parse reads an address a parent typed. It answers ErrInvalid for one that is not allowed.
func Parse(raw string, allow func(u *url.URL) bool) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > maxAddress || strings.ContainsFunc(raw, unicode.IsControl) {
		return nil, ErrInvalid
	}
	u, err := url.Parse(raw)
	if err != nil || !allow(u) {
		return nil, ErrInvalid
	}
	u.Fragment = ""
	return u, nil
}

// Open asks for the file at raw and answers it once the site has started sending an audio
// file of a size that is taken. Redirects are followed, each checked as the address was.
func Open(ctx context.Context, opts Options, raw string) (*File, error) {
	if opts.Allow == nil {
		opts.Allow = Address
	}
	u, err := Parse(raw, opts.Allow)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(ctx)
	opts.Client = streams.SourceClient(opts.Client, raw)
	response, final, err := get(ctx, opts, u)
	if err != nil {
		cancel()
		return nil, err
	}
	file, err := accept(response, final, opts, cancel)
	if err != nil {
		_ = response.Body.Close()
		cancel()
		return nil, err
	}
	return file, nil
}

// get follows redirects to the answer that is not one.
func get(ctx context.Context, opts Options, u *url.URL) (*http.Response, *url.URL, error) {
	for range maxRedirects + 1 {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
		if err != nil {
			return nil, nil, ErrInvalid
		}
		request.Header.Set("User-Agent", UserAgent)
		request.Header.Set("Accept", "*/*")
		response, err := opts.Client.Do(request)
		if err != nil {
			return nil, nil, failure(ctx, err)
		}
		location := response.Header.Get("Location")
		if response.StatusCode < 300 || response.StatusCode >= 400 || location == "" {
			return response, u, nil
		}
		_ = response.Body.Close()
		next, err := u.Parse(location)
		if err != nil || !opts.Allow(next) || sentHome(u, next) {
			return nil, nil, ErrBlocked
		}
		next.Fragment = ""
		u = next
	}
	return nil, nil, ErrRefused
}

// sentHome reports whether a site outside the home network points the server at an address
// inside it. A parent may name a file on the home network; a site elsewhere may not.
func sentHome(from, to *url.URL) bool {
	return !streams.HomeNetwork(from.Hostname()) && streams.HomeNetwork(to.Hostname())
}

// failure names why a request did not get an answer.
func failure(ctx context.Context, err error) error {
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case streams.Blocked(err):
		return ErrBlocked
	}
	return ErrFailed
}

// accept checks the answer is an audio file of a size that is taken, and bounds its body.
func accept(response *http.Response, final *url.URL, opts Options, cancel context.CancelFunc) (*File, error) {
	if response.StatusCode != http.StatusOK {
		return nil, ErrRefused
	}
	if response.ContentLength > opts.MaxBytes {
		return nil, ErrTooBig
	}
	if liveStream(response.Header) {
		return nil, ErrStream
	}
	name := fileName(response.Header.Get("Content-Disposition"), final)
	kind := AudioType(name, response.Header.Get("Content-Type"))
	if kind == "" {
		return nil, ErrNotAudio
	}
	b := &body{rc: response.Body, left: opts.MaxBytes, stall: opts.Stall, cancel: cancel}
	b.timer = time.AfterFunc(opts.Stall, b.stop)
	b.buffered = bufio.NewReaderSize(readerFunc(b.read), sniffBytes)
	head, _ := b.buffered.Peek(sniffBytes)
	if !soundsLikeAudio(head) {
		b.timer.Stop()
		if b.stalled.Load() {
			return nil, ErrStalled
		}
		return nil, ErrNotAudio // a page or another file sent under an audio file's name
	}
	return &File{Name: name, ContentType: kind, Size: response.ContentLength, Body: b}, nil
}

// liveStream reports whether an answer is a radio station's: it names itself the way
// streaming servers do, with headers that start "icy-".
func liveStream(h http.Header) bool {
	for name := range h {
		if strings.HasPrefix(strings.ToLower(name), "icy-") {
			return true
		}
	}
	return false
}

// soundsLikeAudio reports whether a file's first bytes could be audio: a sound or film
// container Go knows, or bytes it knows nothing of. A page, a picture, a PDF or a zip is
// known and is not audio.
func soundsLikeAudio(head []byte) bool {
	kind := http.DetectContentType(head)
	return len(head) > 0 && (kind == "application/octet-stream" || kind == "application/ogg" ||
		strings.HasPrefix(kind, "audio/") || strings.HasPrefix(kind, "video/"))
}

// audioEndings are the audio types Studio files takes, by a file's ending.
func audioEndings() map[string]string {
	return map[string]string{".mp3": "audio/mpeg", ".m4a": "audio/mp4", ".m4b": "audio/mp4", ".aac": "audio/aac", ".wav": "audio/wav",
		".ogg": "audio/ogg", ".opus": "audio/ogg", ".flac": "audio/flac", ".webm": "audio/webm"}
}

// AudioType is the type a fetched file is kept under: by its name's ending where that is a
// known audio ending, else the site's own type when it is one of those. A site that says
// the answer is text, a page or data is believed, whatever the name: "" then, and "" for
// anything that is not audio.
func AudioType(name, header string) string {
	stated, _, _ := mime.ParseMediaType(header)
	stated = strings.ToLower(stated)
	if strings.HasPrefix(stated, "text/") || strings.HasPrefix(stated, "image/") || strings.HasSuffix(stated, "json") || strings.HasSuffix(stated, "xml") {
		return ""
	}
	if kind, ok := audioEndings()[strings.ToLower(path.Ext(name))]; ok {
		return kind
	}
	return statedTypes()[stated]
}

// statedTypes are the names sites give those audio types, each with the one it is kept as.
func statedTypes() map[string]string {
	return map[string]string{"audio/mpeg": "audio/mpeg", "audio/mp3": "audio/mpeg", "audio/mp4": "audio/mp4", "audio/x-m4a": "audio/mp4",
		"audio/m4a": "audio/mp4", "audio/aac": "audio/aac", "audio/wav": "audio/wav", "audio/x-wav": "audio/wav", "audio/wave": "audio/wav",
		"audio/ogg": "audio/ogg", "audio/opus": "audio/ogg", "application/ogg": "audio/ogg", "audio/flac": "audio/flac",
		"audio/x-flac": "audio/flac", "audio/webm": "audio/webm"}
}

// fileName is the name the site gives the file, else the end of its address, else "audio".
func fileName(disposition string, u *url.URL) string {
	if _, params, err := mime.ParseMediaType(disposition); err == nil {
		if name := clean(params["filename"]); name != "" {
			return name
		}
	}
	if name := clean(path.Base(u.Path)); name != "" {
		return name
	}
	return "audio"
}

// clean keeps the last part of a name that may hold a path, without control characters.
func clean(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	name = strings.TrimSpace(path.Base(name))
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, name)
	if name == "." || name == "/" || name == ".." {
		return ""
	}
	return name
}

type readerFunc func(p []byte) (int, error)

func (f readerFunc) Read(p []byte) (int, error) { return f(p) }

// body is a file's bytes, bounded in size and in how long the site may say nothing.
type body struct {
	rc       io.ReadCloser
	buffered *bufio.Reader
	left     int64 // bytes still taken
	stall    time.Duration
	timer    *time.Timer
	cancel   context.CancelFunc
	stalled  atomic.Bool
}

// stop ends a request whose site has said nothing for too long.
func (b *body) stop() {
	b.stalled.Store(true)
	b.cancel()
}

func (b *body) Read(p []byte) (int, error) { return b.buffered.Read(p) }

func (b *body) read(p []byte) (int, error) {
	n, err := b.rc.Read(p)
	switch {
	case b.stalled.Load():
		return 0, ErrStalled
	case n > 0:
		b.timer.Reset(b.stall)
	}
	if b.left -= int64(n); b.left < 0 {
		return 0, ErrTooBig
	}
	if err != nil && err != io.EOF {
		return n, ErrFailed
	}
	return n, err
}

func (b *body) Close() error {
	b.timer.Stop()
	b.cancel()
	return b.rc.Close()
}
