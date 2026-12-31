package yoto

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"time"
)

// Yoto sign-in endpoints and OAuth scopes.
const (
	LoginBase = "https://login.yotoplay.com"
	APIBase   = "https://api.yotoplay.com"
	Audience  = "https://api.yotoplay.com"

	// Built-in public PKCE client registrations and static HTTPS callback relay.
	// Operators can override either client ID via environment variables or Settings.
	DefaultPlayersClientID  = "tpc_sLNKGp8Ds6i3zQwVkbrQDw"
	DefaultStudioClientID   = "tpc_v88cSHrrLQ2H5KVFmMvWSn"
	DefaultCallbackRelayURL = "https://auth.kitandbard.com/callback"

	// The setup guide explains each scope to the parent (GuideWhy.svelte): change it with
	// these lists.
	//
	// ScopesPlayers is what the Players app asks for. family:devices:view must be
	// named explicitly: the player list returns 403 without it, despite the docs.
	ScopesPlayers = "family:library:view family:devices:view family:devices:manage family:devices:control offline_access"

	// ScopesStudio is what the Studio app asks for: content scopes only, never a device
	// scope, so it can be verified. user:content:manage includes the other two
	//; they are named anyway, as the documented inclusion did not hold for devices.
	ScopesStudio = "user:content:manage user:content:view user:icons:manage offline_access"

	// ScopesAll is every scope, for the discovery CLI's single-app sign-in.
	ScopesAll = "family:library:view user:content:view family:devices:view family:devices:manage " +
		"family:devices:control user:icons:manage user:content:manage offline_access"
)

// ErrSignInRequired means there is no usable refresh token; the user must sign in again.
var ErrSignInRequired = errors.New("yoto: sign-in required")

// Token is one OAuth token pair. Refresh tokens are single-use: a caller must store the
// pair returned by Refresh before using its access token.
type Token struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	Expiry       time.Time `json:"expiry"`
}

// LogValue keeps both tokens out of logs.
func (Token) LogValue() slog.Value { return slog.StringValue("[REDACTED]") }

// Valid reports whether the access token is still usable at now with margin to spare.
func (t Token) Valid(now time.Time, margin time.Duration) bool {
	return t.AccessToken != "" && now.Add(margin).Before(t.Expiry)
}

// PKCE holds one authorization attempt: the verifier stays local, the challenge is sent.
type PKCE struct {
	Verifier  string
	Challenge string
	State     string
}

// LogValue keeps the verifier out of logs.
func (PKCE) LogValue() slog.Value { return slog.StringValue("[REDACTED]") }

// NewPKCE draws a verifier and state from rnd (crypto/rand.Reader in production).
func NewPKCE(rnd io.Reader) (PKCE, error) {
	buf := make([]byte, 48+16)
	if _, err := io.ReadFull(rnd, buf); err != nil {
		return PKCE{}, fmt.Errorf("pkce random: %w", err)
	}
	enc := base64.RawURLEncoding
	verifier := enc.EncodeToString(buf[:48])
	sum := sha256.Sum256([]byte(verifier))
	return PKCE{Verifier: verifier, Challenge: enc.EncodeToString(sum[:]), State: enc.EncodeToString(buf[48:])}, nil
}

// OAuth is a public PKCE client registered by the self-hoster.
type OAuth struct {
	HTTP        *http.Client
	ClientID    string
	RedirectURI string
	Scope       string // ScopesPlayers, ScopesStudio or ScopesAll
	LoginBase   string // LoginBase in production; a test server in tests
}

// AuthorizeURL is where the user's browser goes to sign in.
func (o OAuth) AuthorizeURL(p PKCE) string {
	q := url.Values{
		"audience":              {Audience},
		"scope":                 {o.Scope},
		"response_type":         {"code"},
		"client_id":             {o.ClientID},
		"code_challenge":        {p.Challenge},
		"code_challenge_method": {"S256"},
		"redirect_uri":          {o.RedirectURI},
		"state":                 {p.State},
	}
	return o.LoginBase + "/authorize?" + q.Encode()
}

// Exchange trades an authorization code for the first token pair.
func (o OAuth) Exchange(ctx context.Context, now time.Time, p PKCE, code string) (Token, error) {
	return o.token(ctx, now, url.Values{
		"grant_type":    {"authorization_code"},
		"client_id":     {o.ClientID},
		"code_verifier": {p.Verifier},
		"code":          {code},
		"redirect_uri":  {o.RedirectURI},
	}, "")
}

// Refresh spends refreshToken and returns the new pair. The old refresh token must be
// treated as gone from this point, whatever the result.
func (o OAuth) Refresh(ctx context.Context, now time.Time, refreshToken string) (Token, error) {
	if refreshToken == "" {
		return Token{}, ErrSignInRequired
	}
	return o.token(ctx, now, url.Values{
		"grant_type":    {"refresh_token"},
		"client_id":     {o.ClientID},
		"refresh_token": {refreshToken},
	}, refreshToken)
}

// maxTokenBody bounds a token response; real ones are a few KB.
const maxTokenBody = 64 << 10

func (o OAuth) token(ctx context.Context, now time.Time, form url.Values, oldRefresh string) (Token, error) {
	resp, err := o.sendTokenRequest(ctx, form, oldRefresh != "")
	if err != nil {
		return Token{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxTokenBody))
	if err != nil {
		return Token{}, fmt.Errorf("token response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		// The body may echo the code or token, so only its OAuth error code is kept.
		return Token{}, &OAuthError{Status: resp.StatusCode, Code: oauthErrorCode(body)}
	}
	var r struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int64  `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &r); err != nil || r.AccessToken == "" {
		return Token{}, errors.New("token response: missing access_token")
	}
	if r.RefreshToken == "" {
		r.RefreshToken = oldRefresh
	}
	return Token{
		AccessToken:  r.AccessToken,
		RefreshToken: r.RefreshToken,
		Expiry:       now.Add(time.Duration(r.ExpiresIn) * time.Second),
	}, nil
}

// OAuthError is a non-200 answer from the token endpoint, without the response body.
type OAuthError struct {
	Status int
	Code   string // e.g. "invalid_grant"; empty if the body had none
}

func (e *OAuthError) Error() string {
	if e.Code == "" {
		return fmt.Sprintf("yoto token endpoint: HTTP %d", e.Status)
	}
	return fmt.Sprintf("yoto token endpoint: HTTP %d %s", e.Status, e.Code)
}

// Is makes an invalid_grant answer match ErrSignInRequired.
func (e *OAuthError) Is(target error) bool {
	return target == ErrSignInRequired && e.Code == "invalid_grant"
}

// oauthErrorCode extracts the "error" field if it is a short plain identifier.
func oauthErrorCode(body []byte) string {
	var r struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(body, &r) != nil || len(r.Error) > 64 {
		return ""
	}
	for _, c := range r.Error {
		if (c < 'a' || c > 'z') && c != '_' {
			return ""
		}
	}
	return r.Error
}

// redactURLError drops the URL from a *url.Error, which can carry credentials.
func redactURLError(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return fmt.Errorf("%s: %w", ue.Op, ue.Err)
	}
	return err
}
