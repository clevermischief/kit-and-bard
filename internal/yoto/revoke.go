package yoto

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// Revoke asks Yoto's sign-in server to stop accepting refreshToken, at the revocation
// address its OpenID metadata names (RFC 7009). A public PKCE client sends only its
// client ID. A nil error means Yoto answered 200; that does not prove the token is dead,
// so callers check with one Refresh afterwards.
func (o OAuth) Revoke(ctx context.Context, refreshToken string) error {
	if refreshToken == "" {
		return ErrSignInRequired
	}
	form := url.Values{
		"client_id":       {o.ClientID},
		"token":           {refreshToken},
		"token_type_hint": {"refresh_token"},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.LoginBase+"/oauth/revoke",
		strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("revoke request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.GetBody = nil // the refresh token must never be replayed by a redirect
	resp, err := o.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("revoke request: %w", redactURLError(err))
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxTokenBody))
	if err != nil {
		return fmt.Errorf("revoke response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return &OAuthError{Status: resp.StatusCode, Code: oauthErrorCode(body)}
	}
	return nil
}

// SilentAuthorizeURL is AuthorizeURL with prompt=none: Yoto shows no page and sends the
// browser straight back to the callback, with a code if the account still allows the app,
// or an error such as consent_required or login_required. A code from it is never
// exchanged; it only answers whether the app is still allowed.
func (o OAuth) SilentAuthorizeURL(p PKCE) string {
	return o.AuthorizeURL(p) + "&" + url.Values{"prompt": {"none"}}.Encode()
}
