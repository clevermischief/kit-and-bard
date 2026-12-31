package server

import (
	"errors"
	"net/http"
	"strings"

	"kitandbard/internal/apikey"
)

// jukeboxPageFile is the drop-in jukebox page's own build entry. It is served
// only at /jukebox/<secret>, never by its file name, so it always carries its own headers.
const jukeboxPageFile = "jukebox.html"

// jukeboxCSP is the jukebox page's security policy. It reaches only this server: covers
// come through the jukebox's art addresses, so no outside image is needed. Unlike the
// dashboard it may be framed, by the jukebox's dashboard addresses or, when none are
// listed, by any page.
func jukeboxCSP(ancestors string) string {
	return "default-src 'self'; script-src 'self'; img-src 'self' data:; connect-src 'self'; " +
		"style-src 'self' 'unsafe-inline'; font-src 'self'; object-src 'none'; base-uri 'none'; " +
		"form-action 'none'; frame-ancestors " + ancestors
}

// jukeboxFrameAncestors lists who may frame the page: this server and the jukebox's
// dashboard addresses, or anyone when the list is empty.
func jukeboxFrameAncestors(j apikey.Key) string {
	if len(j.Origins) == 0 {
		return "*"
	}
	return "'self' " + strings.Join(j.Origins, " ")
}

// jukeboxPageRoute serves the page for a jukebox link. The page reads its secret from its
// own address and then uses only the jukebox API. A link that does not work still gets the
// page, which shows a picture of that (status 404), so a framed dashboard never shows a
// browser error.
func (a *accountHandlers) jukeboxPageRoute(w http.ResponseWriter, r *http.Request) {
	if len(a.jukeboxPage) == 0 {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(notBuiltPage))
		return
	}
	address := clientIP(r)
	if !a.keyLimits.attemptAllowed(address, a.opts.Now()) {
		w.Header().Set("Retry-After", "60")
		http.Error(w, "too many requests", http.StatusTooManyRequests)
		return
	}
	status, ancestors := http.StatusOK, "*"
	j, err := a.opts.Keys.Authenticate(r.Context(), r.PathValue("secret"), address)
	switch {
	case errors.Is(err, apikey.ErrNotFound), errors.Is(err, apikey.ErrExpired):
		a.keyLimits.failed(address, a.opts.Now())
		status = http.StatusNotFound
	case err != nil:
		status = http.StatusServiceUnavailable
	case !j.IsJukebox():
		status = http.StatusNotFound
	default:
		ancestors = jukeboxFrameAncestors(j)
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	// The address holds the secret: never kept by a cache, never indexed.
	h.Set("Cache-Control", "no-store")
	h.Set("X-Robots-Tag", "noindex, nofollow")
	h.Set("Content-Security-Policy", jukeboxCSP(ancestors))
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		_, _ = w.Write(a.jukeboxPage)
	}
}
