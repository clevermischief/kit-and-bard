package vault

import (
	"crypto/cipher"
	"errors"
	"io"

	"kitandbard/internal/vault/credential"
)

func newCipher(key []byte) (cipher.AEAD, error) { return credential.NewCipher(key) }

func (v *Vault) seal(secret string) ([]byte, error) {
	nonce := make([]byte, v.cipher.NonceSize())
	if _, err := io.ReadFull(v.random, nonce); err != nil {
		return nil, errors.New("cannot generate encryption nonce")
	}
	return v.cipher.Seal(nonce, nonce, []byte(secret), []byte(credential.AdditionalData)), nil
}

func (v *Vault) unseal(body []byte) (string, error) {
	n := v.cipher.NonceSize()
	if len(body) < n {
		return "", errors.New("invalid encrypted account credential")
	}
	plain, err := v.cipher.Open(nil, body[:n], body[n:], []byte(credential.AdditionalData))
	if err != nil {
		return "", errors.New("cannot decrypt account credential; check the master key")
	}
	return string(plain), nil
}
