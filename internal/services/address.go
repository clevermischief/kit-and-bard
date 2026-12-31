package services

import (
	"net/url"
	"strings"
)

const (
	maxAddress = 512
	maxHost    = 255
	maxID      = 128

	idCharacters = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789._~-"
)

// base is a service's saved address: an origin and a path that every call's path follows.
type base struct {
	origin string // scheme://host[:port], lower case
	path   string // "" or such as "/apps/v1": never a trailing slash
	host   string // host[:port], the only part of the address shown back
}

// parseBase checks an address a parent typed: http or https, a host, no name or password,
// no query or fragment, at most 512 characters. A trailing slash is dropped.
func parseBase(raw string) (base, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > maxAddress || strings.ContainsAny(raw, "?#\\") || !printable(raw) {
		return base{}, ErrInvalid
	}
	u, err := url.Parse(raw)
	if err != nil || !plainAddress(u) {
		return base{}, ErrInvalid
	}
	host := strings.ToLower(u.Host)
	return base{origin: u.Scheme + "://" + host, path: strings.TrimRight(u.EscapedPath(), "/"), host: host}, nil
}

// plainAddress reports whether a parsed address is http or https with a host and nothing
// before it, and a path that only goes down.
func plainAddress(u *url.URL) bool {
	if (u.Scheme != "http" && u.Scheme != "https") || u.Opaque != "" || u.User != nil {
		return false
	}
	if u.Hostname() == "" || strings.HasSuffix(u.Host, ":") || len(u.Host) > maxHost {
		return false
	}
	for _, segment := range strings.Split(u.Path, "/") {
		if segment == "." || segment == ".." {
			return false
		}
	}
	return true
}

func (b base) String() string { return b.origin + b.path }

// address is the one place the address of a call is made: the saved base, then the words
// and ids of a path of this profile, each checked. A caller hands over path segments, never
// a path, so nothing a service or a browser sends can point a call, and the key with it,
// at another place.
func (b base) address(query url.Values, segments ...string) (string, error) {
	var out strings.Builder
	out.WriteString(b.origin)
	out.WriteString(b.path)
	for _, segment := range segments {
		if !validID(segment) {
			return "", ErrInvalid
		}
		out.WriteString("/")
		out.WriteString(segment)
	}
	if len(query) > 0 {
		out.WriteString("?")
		out.WriteString(query.Encode())
	}
	return out.String(), nil
}

// ValidID accepts the contract's ids: 1 to 128 characters from A-Z a-z 0-9 . _ ~ -. The
// two that would walk a path, "." and "..", are refused.
func ValidID(id string) bool { return validID(id) }

func validID(id string) bool {
	if id == "" || len(id) > maxID || id == "." || id == ".." {
		return false
	}
	for i := 0; i < len(id); i++ {
		if strings.IndexByte(idCharacters, id[i]) < 0 {
			return false
		}
	}
	return true
}

// printable reports whether text has no space and no control character.
func printable(text string) bool {
	for _, r := range text {
		if r <= ' ' || r == 0x7f {
			return false
		}
	}
	return true
}

// streamAddress accepts what a player can be given: an absolute http or https address with
// a host and no name or password. It is kept as the service wrote it.
func streamAddress(raw string) bool {
	if raw == "" || len(raw) > 2048 || !printable(raw) {
		return false
	}
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && u.User == nil
}
