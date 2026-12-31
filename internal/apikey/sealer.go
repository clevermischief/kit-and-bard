package apikey

import (
	"crypto/cipher"
	"encoding/base64"
	"errors"
	"io"
)

// sealedData binds a sealed link secret to its use, so no other sealed value opens as one.
// sealedData binds a sealed secret to its use. Secrets sealed with the old
// "jukebox-secret" label can no longer be opened. Use New key to replace them.
const sealedData = "kitandbard/default/api-key-secret"

// CipherSealer seals link secrets with the master key's cipher, as notification
// channel secrets are. The sealed form is base64 text: nonce, then ciphertext.
type CipherSealer struct {
	aead   cipher.AEAD
	random io.Reader
}

func NewCipherSealer(aead cipher.AEAD, random io.Reader) (*CipherSealer, error) {
	if aead == nil || random == nil {
		return nil, errors.New("a key sealer needs a cipher and randomness")
	}
	return &CipherSealer{aead: aead, random: random}, nil
}

func (c *CipherSealer) Seal(secret string) (string, error) {
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := io.ReadFull(c.random, nonce); err != nil {
		return "", errors.New("cannot generate encryption nonce")
	}
	return base64.StdEncoding.EncodeToString(c.aead.Seal(nonce, nonce, []byte(secret), []byte(sealedData))), nil
}

func (c *CipherSealer) Open(sealed string) (string, error) {
	body, err := base64.StdEncoding.DecodeString(sealed)
	n := c.aead.NonceSize()
	if err != nil || len(body) < n {
		return "", errors.New("invalid sealed key secret")
	}
	plain, err := c.aead.Open(nil, body[:n], body[n:], []byte(sealedData))
	if err != nil || !ValidSecret(string(plain)) {
		return "", errors.New("cannot open key secret; check the master key")
	}
	return string(plain), nil
}
