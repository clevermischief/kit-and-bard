// Package credential defines the local account encryption format without storage or runtime dependencies.
package credential

import (
	"crypto/aes"
	"crypto/cipher"
	"errors"
)

// AdditionalData binds ciphertext to this installation account format.
const AdditionalData = "kitandbard/default/account"

// NewCipher constructs the AES-256-GCM cipher used by the local account vault.
func NewCipher(key []byte) (cipher.AEAD, error) {
	if len(key) != 32 {
		return nil, errors.New("master key must contain exactly 32 bytes")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// Validate authenticates an encrypted recovery credential with its
// existing key, without constructing a vault, returning plaintext, changing a
// refresh marker or contacting the provider. Empty ciphertext means no grant.
func Validate(key, body []byte) error {
	aead, err := NewCipher(key)
	if err != nil {
		return err
	}
	if len(body) == 0 {
		return nil
	}
	n := aead.NonceSize()
	if len(body) < n {
		return errors.New("invalid encrypted account credential")
	}
	plain, err := aead.Open(nil, body[:n], body[n:], []byte(AdditionalData))
	defer clear(plain)
	if err != nil || len(plain) == 0 {
		return errors.New("cannot authenticate account credential with the retained master key")
	}
	return nil
}
