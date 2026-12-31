package vault

import (
	"context"
	"errors"
)

// Inspect checks locally stored credentials without acquiring the refresh lock,
// contacting the provider, refreshing, or changing account state. An active
// refresh is healthy and must not block a readiness probe behind network I/O.
func (v *Vault) Inspect(ctx context.Context) (string, error) {
	state, err := v.repo.Account(ctx)
	if err != nil {
		return "", err
	}
	switch state.Status {
	case "not_linked", "needs_sign_in":
		return state.Status, nil // The setup/sign-in screens are still ready to serve.
	case "ok":
		if v.cipher == nil {
			return "", errors.New("credential vault unavailable")
		}
		if secret, err := v.unseal(state.RefreshCipher); err != nil || secret == "" {
			return "", errors.New("stored credential unavailable")
		}
		if state.RefreshInProgress != 0 {
			return "refreshing", nil
		}
		return "ok", nil
	default:
		return "", errors.New("invalid account state")
	}
}
