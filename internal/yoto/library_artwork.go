package yoto

import (
	"net/url"
	"strconv"
	"strings"
)

// SafeLibraryArtworkURL accepts the observed public image CDN's bounded width
// transform. Credential-bearing queries and arbitrary origins remain excluded.
func SafeLibraryArtworkURL(raw string) string {
	if raw == "" || len(raw) > 2048 {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Fragment != "" || u.Port() != "" {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	if !strings.HasSuffix(host, ".yotoplay.com") && host != "cdn.yoto.io" {
		return ""
	}
	if !validLibraryImageQuery(u) {
		return ""
	}
	return u.String()
}

func validLibraryImageQuery(u *url.URL) bool {
	if u.RawQuery == "" {
		return !u.ForceQuery
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(query) != 1 || len(query["width"]) != 1 {
		return false
	}
	value := query.Get("width")
	if strings.Trim(value, "0123456789") != "" {
		return false
	}
	width, err := strconv.Atoi(value)
	return err == nil && width >= 1 && width <= 4000
}
