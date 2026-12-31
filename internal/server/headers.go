package server

import (
	"crypto/sha256"
	"encoding/base64"
	"net/http"
)

// cspFor builds the Content-Security-Policy. The inline theme script
// is allowed by its hash, not a nonce, so a service-worker-cached index.html stays valid.
// connect-src allows any https host: Yoto's upload bucket and, for the builder, a file the
// parent asks the browser to download from a web address and upload. media-src allows
// any https audio so a parent can listen to a card's stream on their own device.
// Scripts and frames stay restricted, so no other site can run code here.
func cspFor(inlineScripts ...string) string {
	scriptSrc := "script-src 'self'"
	for _, s := range inlineScripts {
		sum := sha256.Sum256([]byte(s))
		scriptSrc += " 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
	}
	return "default-src 'self'; " + scriptSrc + "; " +
		"img-src 'self' data: blob: https://*.yotoplay.com https://cdn.yoto.io; " +
		"media-src 'self' blob: https:; " +
		"connect-src 'self' https:; " +
		"style-src 'self' 'unsafe-inline'; font-src 'self'; " +
		"object-src 'none'; base-uri 'none'; frame-ancestors 'none'"
}

// securityHeaders adds the headers every response carries.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		next.ServeHTTP(w, r)
	})
}
