package auth

import "errors"

const (
	// ModeNone bypasses account login on a trusted network; request guards still apply.
	ModeNone = "none"
	// ModeAdmin requires the instance administrator's credentials.
	ModeAdmin = "admin"
)

// NormalizeMode keeps existing local-mode installs compatible while presenting
// precisely two access choices. Unknown values never downgrade to no-login mode.
func NormalizeMode(value string) (string, error) {
	switch value {
	case "", ModeNone:
		return ModeNone, nil
	case ModeAdmin, "local":
		return ModeAdmin, nil
	default:
		return "", errors.New("AUTH_MODE must be none or admin (local is a legacy alias for admin)")
	}
}

// LocalOwner returns the fixed boundary principal used in AUTH_MODE=none so
// route authorization checks always evaluate an explicit Principal.
func LocalOwner() Principal {
	return Principal{ID: 0, Name: "", Role: "admin"}
}
