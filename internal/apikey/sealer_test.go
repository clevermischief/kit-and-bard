package apikey

import (
	"crypto/rand"
	"strings"
	"testing"

	"kitandbard/internal/vault/credential"
)

func testSealer(t *testing.T) *CipherSealer {
	t.Helper()
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	aead, err := credential.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	sealer, err := NewCipherSealer(aead, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return sealer
}

func TestSealedSecretsOpenOnlyWithTheirKey(t *testing.T) {
	secret := strings.Repeat("Q", SecretLength)
	sealer := testSealer(t)
	sealed, err := sealer.Seal(secret)
	if err != nil || strings.Contains(sealed, secret) {
		t.Fatal("the secret must be sealed", err)
	}
	if again, _ := sealer.Seal(secret); again == sealed {
		t.Fatal("each seal needs a fresh nonce")
	}
	if opened, err := sealer.Open(sealed); err != nil || opened != secret {
		t.Fatal(opened, err)
	}
	if _, err := testSealer(t).Open(sealed); err == nil {
		t.Fatal("another master key opened the secret")
	}
	for _, bad := range []string{"", "!!", sealed[:len(sealed)-4] + "AAAA"} {
		if _, err := sealer.Open(bad); err == nil {
			t.Fatal("a damaged seal opened", bad)
		}
	}
}

// Settings can show a jukebox's address again: List carries the current secret, a new key
// replaces it, and a jukebox whose secret was never kept (or cannot be opened) has none.
func TestServiceKeepsTheSecretForSettings(t *testing.T) {
	s, store := testService(t)
	ctx := t.Context()
	made, secret, err := s.Create(ctx, Key{Name: "a", AllPlayers: true, AllCards: true, Permissions: AllControls()})
	if err != nil || made.Secret != secret || store.sealed == "" || strings.Contains(store.sealed, secret) {
		t.Fatal("create must keep the secret sealed and answer with it", err)
	}
	if list, err := s.List(ctx); err != nil || list[0].Secret != secret {
		t.Fatal("the address is not shown again", list, err)
	}
	rotated, fresh, err := s.Rotate(ctx, made.ID)
	if err != nil || rotated.Secret != fresh {
		t.Fatal(err)
	}
	if list, _ := s.List(ctx); list[0].Secret != fresh {
		t.Fatal("the old address is still shown after a new key")
	}
}

// An edit keeps the address; a secret that was never kept (or cannot be opened) shows none,
// and the link itself still works.
func TestServiceShowsNoSecretItCannotOpen(t *testing.T) {
	s, store := testService(t)
	ctx := t.Context()
	_, fresh, err := s.Create(ctx, Key{Name: "a", AllPlayers: true, AllCards: true, Permissions: AllControls()})
	if err != nil {
		t.Fatal(err)
	}
	if updated, err := s.Update(ctx, Key{ID: 1, Name: "b", AllPlayers: true, AllCards: true, Permissions: AllControls(), Revision: 1, SecretSealed: store.sealed}); err != nil || updated.Secret != fresh {
		t.Fatal("an edit forgot the address", updated.Secret, err)
	}
	for _, sealed := range []string{"", "not sealed"} {
		store.sealed = sealed
		if list, err := s.List(ctx); err != nil || list[0].Secret != "" {
			t.Fatal("a secret that was never kept is shown", list, err)
		}
	}
	if _, err := s.Authenticate(ctx, fresh, "192.168.1.20"); err != nil {
		t.Fatal("a lost seal must not break the link itself", err)
	}
}
