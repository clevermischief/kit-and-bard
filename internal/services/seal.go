package services

import (
	"crypto/cipher"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
)

// additionalData binds a sealed connection to this use, apart from the account vault,
// alert channels and API key secrets, so no other sealed value opens as one.
const additionalData = "kitandbard/default/connected-service"

// secret is what is sealed for a connection: its base address and its key together, so a
// key can only ever be opened beside the address it was issued for.
type secret struct {
	Base string `json:"base"`
	Key  string `json:"key"`
}

func (secret) LogValue() slog.Value { return slog.StringValue("[REDACTED]") }

// sealer seals and opens connection secrets with the master key's cipher, as alert
// channels are sealed: nonce, then ciphertext.
type sealer struct {
	key    cipher.AEAD
	random io.Reader
}

func (s sealer) seal(value secret) ([]byte, error) {
	plain, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	defer clear(plain)
	nonce := make([]byte, s.key.NonceSize())
	if _, err := io.ReadFull(s.random, nonce); err != nil {
		return nil, errors.New("cannot generate encryption nonce")
	}
	return s.key.Seal(nonce, nonce, plain, []byte(additionalData)), nil
}

// open returns where a connection's calls go and the key they carry.
func (s sealer) open(sealed []byte) (target, error) {
	n := s.key.NonceSize()
	if len(sealed) < n {
		return target{}, Failure{Code: FailSealed}
	}
	plain, err := s.key.Open(nil, sealed[:n], sealed[n:], []byte(additionalData))
	defer clear(plain)
	var value secret
	if err != nil || json.Unmarshal(plain, &value) != nil {
		return target{}, Failure{Code: FailSealed}
	}
	at, err := parseBase(value.Base)
	if err != nil || !validKey(value.Key) {
		return target{}, Failure{Code: FailSealed}
	}
	return target{base: at, key: value.Key}, nil
}
