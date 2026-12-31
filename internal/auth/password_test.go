package auth

import (
	"crypto/rand"
	"testing"
)

func TestPasswordPolicyAndIndependentSalts(t *testing.T) {
	if _, err := hashPassword(rand.Reader, "too short"); err == nil {
		t.Fatal("short password accepted")
	}
	a, err := hashPassword(rand.Reader, "a long passphrase")
	if err != nil {
		t.Fatal(err)
	}
	b, err := hashPassword(rand.Reader, "a long passphrase")
	if err != nil {
		t.Fatal(err)
	}
	if a == b || !verifyPassword(a, "a long passphrase") || verifyPassword(a, "wrong") {
		t.Fatal("password salt or verification failure")
	}
}

func BenchmarkPasswordVerify(b *testing.B) {
	hash, err := hashPassword(rand.Reader, "a long passphrase")
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for b.Loop() {
		if !verifyPassword(hash, "a long passphrase") {
			b.Fatal("password verification failed")
		}
	}
}
