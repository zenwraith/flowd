package secret

import (
	"encoding/base64"
	"testing"
)

func TestAESGCMRoundTrip(t *testing.T) {
	key := base64.StdEncoding.EncodeToString(make([]byte, 32))
	a, err := New(key)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	plaintext := "my-tenant-access-token-123"
	ct, err := a.Encrypt(plaintext)
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	got, err := a.Decrypt(ct)
	if err != nil {
		t.Fatalf("Decrypt: %v", err)
	}
	if got != plaintext {
		t.Errorf("got %q, want %q", got, plaintext)
	}
}

func TestAESGCMRejectsShortCiphertext(t *testing.T) {
	key := base64.StdEncoding.EncodeToString(make([]byte, 32))
	a, _ := New(key)
	if _, err := a.Decrypt([]byte{0x01, 0x02}); err == nil {
		t.Error("expected error on too-short ciphertext")
	}
}

func TestAESGCMRejectsBadKey(t *testing.T) {
	if _, err := New(""); err == nil {
		t.Error("expected error on empty key")
	}
	if _, err := New("not-base64!"); err == nil {
		t.Error("expected error on invalid base64")
	}
	short := base64.StdEncoding.EncodeToString(make([]byte, 16))
	if _, err := New(short); err == nil {
		t.Error("expected error on wrong key length")
	}
}
