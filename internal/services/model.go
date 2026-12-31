// Package services holds the home services a parent connected: programs on the home
// network that answer the media-catalog profile, major 1, so Studio can pick a title from
// one and get the address a player plays. It works with any program that answers the
// contract and names none. A service's address and key are sealed with the master key and
// never shown back; only the host is. Nothing a service says when it refuses or fails is
// kept or passed on: a failed call becomes one short code.
package services

import (
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// MaxConnections bounds the list a parent keeps and the work of showing it.
const MaxConnections = 8

// StatusOK is a connection's last status when its service answered as the contract says.
const StatusOK = "ok"

const (
	maxKey      = 512
	maxName     = 60
	maxFeatures = 16
	maxGrants   = 16
)

var (
	ErrInvalid  = errors.New("invalid connected service")
	ErrNotFound = errors.New("connected service not found")
	ErrTooMany  = errors.New("too many connected services")
)

// Why a call to a service did not work. These codes are all that is kept of a failure.
const (
	FailUnreachable = "unreachable"          // no connection, or it broke
	FailTimeout     = "timeout"              // no answer in time
	FailAddress     = "address_refused"      // the name leads to an address this server never calls
	FailRedirect    = "redirected"           // the service sent the call elsewhere
	FailKey         = "key_refused"          // 401: the key is missing, wrong or withdrawn
	FailGrant       = "not_granted"          // 403: the key does not allow this
	FailNotFound    = "not_found"            // 404: no such source, title or picture
	FailRefused     = "refused"              // 400: the service did not take the request
	FailListener    = "listener_unavailable" // 409: that listener cannot play that title
	FailUnavailable = "unavailable"          // the service cannot answer now
	FailAnswer      = "bad_answer"           // not the answer the contract describes
	FailUnsupported = "unsupported"          // 422: a skip or speed the player does not take
	FailTooLarge    = "too_large"            // more than this server reads
	FailFormat      = "not_a_service"        // the address does not answer as a connection
	FailProfile     = "no_catalog"           // the service has no media-catalog, major 1
	FailSealed      = "key_unreadable"       // the saved key does not open; check the master key
	// FailFiles and FailPreparing (files.go): 409 on a title's files.
)

// Failure is a call to a service that did not work. It carries a code and, for a 409 that
// asked the caller to come back, how long to wait and how far it is: never the service's
// words, the rest of its answer, its address or the key.
type Failure struct {
	Code     string
	Wait     time.Duration
	Progress Progress
}

func (f Failure) Error() string { return "connected service call failed: " + f.Code }

// Connection is what the dashboard sees of a connected service: never its key, and of its
// address only the host.
type Connection struct {
	ID         int64
	Name       string
	Host       string
	Features   []string // what the service said its catalog offers
	Grants     []string // what the service said the key may do
	Reports    bool     // the service takes listening reports (listening-reports, major 1)
	HasKey     bool     // false when the saved key no longer opens
	LastStatus string   // StatusOK or a Fail code from the last check
	LastAt     int64    // when it was last checked, Unix milliseconds
	LastOKAt   int64    // when a check last worked
}

// Stored is a connection row with its sealed address and key.
type Stored struct {
	Connection
	Sealed []byte
}

// Input connects a service: its base address, the key it issued and an optional name.
type Input struct {
	Address string
	Key     string
	Name    string
}

func (Input) LogValue() slog.Value { return slog.StringValue("[REDACTED]") }

func (in Input) validate() (base, error) {
	if !validKey(in.Key) || utf8.RuneCountInString(strings.TrimSpace(in.Name)) > maxName {
		return base{}, ErrInvalid
	}
	return parseBase(in.Address)
}

// validKey accepts what can travel in an Authorization header: visible ASCII, no spaces.
func validKey(key string) bool {
	if key == "" || len(key) > maxKey {
		return false
	}
	for i := 0; i < len(key); i++ {
		if key[i] <= ' ' || key[i] > '~' {
			return false
		}
	}
	return true
}

// clip keeps at most limit characters of text a service sent, with the space around it gone.
func clip(text string, limit int) string {
	runes := []rune(strings.TrimSpace(strings.ToValidUTF8(text, "")))
	if len(runes) > limit {
		runes = runes[:limit]
	}
	return strings.TrimSpace(string(runes))
}

// clipList clips each entry, drops the empty ones and keeps at most count.
func clipList(values []string, count, limit int) []string {
	out := make([]string, 0, min(len(values), count))
	for _, value := range values {
		if value = clip(value, limit); value != "" && len(out) < count {
			out = append(out, value)
		}
	}
	return out
}

// grantList keeps the grants a service named that are shaped like the contract's own.
func grantList(values []string) []string {
	out := []string{}
	for _, value := range values {
		if validID(value) && len(value) <= 40 && len(out) < maxGrants && !slices.Contains(out, value) {
			out = append(out, value)
		}
	}
	return out
}

// featureList keeps the features a service named that are shaped like the contract's own.
func featureList(values []string) []string {
	out := []string{}
	for _, value := range values {
		if validID(value) && len(value) <= 40 && len(out) < maxFeatures {
			out = append(out, value)
		}
	}
	return out
}
