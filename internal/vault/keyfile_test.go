package vault

import (
	"bytes"
	"context"
	"crypto/rand"
	"os"
	"path/filepath"
	"testing"
)

func TestMasterKeySurvivesRestartAndNeverRegeneratesForExistingSecrets(t *testing.T) {
	path := filepath.Join(t.TempDir(), "keys", "master.key")
	key, err := LoadKey(t.Context(), path, true, rand.Reader)
	if err != nil || len(key) != 32 {
		t.Fatal("key creation failed")
	}
	again, err := LoadKey(t.Context(), path, false, rand.Reader)
	if err != nil || !bytes.Equal(key, again) {
		t.Fatal("master key changed on restart")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadKey(t.Context(), path, false, rand.Reader); err == nil {
		t.Fatal("lost key silently regenerated")
	}
	if err := os.WriteFile(path, []byte("broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadKey(t.Context(), path, true, rand.Reader); err == nil {
		t.Fatal("invalid key replaced")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := LoadKey(ctx, path, true, rand.Reader); err == nil {
		t.Fatal("canceled key read accepted")
	}
}
