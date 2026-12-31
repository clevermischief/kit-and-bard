package apikey

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"io"
	"strconv"
	"strings"
)

// SecretLength is the length of a key's random part: 32 random bytes, unpadded base64url.
const SecretLength = 43

// SecretPrefix starts every new key, so a leaked key is easy to spot in a log or a
// pasted config. Keys made before it have no prefix and keep working.
const SecretPrefix = "kb_"

// newSecret draws a fresh key.
func newSecret(random io.Reader) (string, error) {
	buf := make([]byte, 32)
	if _, err := io.ReadFull(random, buf); err != nil {
		return "", err
	}
	return SecretPrefix + base64.RawURLEncoding.EncodeToString(buf), nil
}

// ValidSecret checks a presented key's shape before it is hashed and looked up.
func ValidSecret(secret string) bool {
	secret = strings.TrimPrefix(secret, SecretPrefix)
	if len(secret) != SecretLength {
		return false
	}
	_, err := base64.RawURLEncoding.DecodeString(secret)
	return err == nil
}

// hashSecret is what the store keeps. The secret has 256 random bits, so a plain SHA-256
// is enough; a password hash would only slow every request.
func hashSecret(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

// ArtPass is the part of a key's cover addresses that admits them without the Bearer
// header, so a dashboard can show a cover in a plain <img>. It is the key's ID and a
// signature made with the stored secret hash: it reveals nothing about the secret, admits
// only covers, and stops working when the secret is rotated or the key deleted.
func (j Key) ArtPass() string {
	return strconv.FormatInt(j.ID, 10) + "-" + artSignature(j.SecretHash)
}

func artSignature(hash string) string {
	mac := hmac.New(sha256.New, []byte(hash))
	mac.Write([]byte("kitandbard api key art v1"))
	return hex.EncodeToString(mac.Sum(nil))[:32]
}

// parseArtPass splits an art pass into the key ID and its signature.
func parseArtPass(pass string) (int64, string, bool) {
	idText, signature, ok := strings.Cut(pass, "-")
	id, err := strconv.ParseInt(idText, 10, 64)
	if !ok || err != nil || id <= 0 || len(signature) != 32 {
		return 0, "", false
	}
	return id, signature, true
}
