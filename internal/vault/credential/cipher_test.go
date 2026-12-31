package credential

import (
	"bytes"
	"testing"
)

func TestValidateAuthenticatesWithoutReturningCredential(t *testing.T) {
	key := bytes.Repeat([]byte{7}, 32)
	cipher, err := NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	nonce := make([]byte, cipher.NonceSize())
	body := cipher.Seal(nonce, nonce, []byte("test-refresh"), []byte(AdditionalData))
	if err := Validate(key, body); err != nil {
		t.Fatal(err)
	}
	if err := Validate(key, nil); err != nil {
		t.Fatal("unlinked account rejected", err)
	}
	for _, input := range []struct{ key, body []byte }{
		{nil, body}, {bytes.Repeat([]byte{9}, 32), body}, {key, []byte("short")}, {key, make([]byte, 50)},
		{key, cipher.Seal(nonce, nonce, nil, []byte(AdditionalData))},
		{key, cipher.Seal(nonce, nonce, []byte("test-refresh"), []byte("wrong-account"))},
	} {
		if err := Validate(input.key, input.body); err == nil {
			t.Fatal("invalid credential authenticated")
		}
	}
}
