// Package secret implements at-rest encryption for sensitive values (per-tenant
// Meta access tokens). It implements ports.TokenCrypto with AES-256-GCM and a
// random nonce per encryption (PRD NFR-4).
package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io"
)

// AESGCM encrypts and decrypts short strings (Meta tokens) with AES-256-GCM.
type AESGCM struct {
	aead cipher.AEAD
}

// New builds an AESGCM from a 32-byte key supplied as standard base64.
func New(keyB64 string) (*AESGCM, error) {
	if keyB64 == "" {
		return nil, errors.New("secret: empty key")
	}
	key, err := base64.StdEncoding.DecodeString(keyB64)
	if err != nil {
		return nil, errors.New("secret: key is not valid base64")
	}
	if len(key) != 32 {
		return nil, errors.New("secret: key must decode to 32 bytes (AES-256)")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &AESGCM{aead: aead}, nil
}

// Encrypt returns nonce || ciphertext (the nonce is prepended for self-contained storage).
func (a *AESGCM) Encrypt(plaintext string) ([]byte, error) {
	nonce := make([]byte, a.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	return a.aead.Seal(nonce, nonce, []byte(plaintext), nil), nil
}

// Decrypt reverses Encrypt.
func (a *AESGCM) Decrypt(ct []byte) (string, error) {
	ns := a.aead.NonceSize()
	if len(ct) < ns {
		return "", errors.New("secret: ciphertext too short")
	}
	nonce, body := ct[:ns], ct[ns:]
	pt, err := a.aead.Open(nil, nonce, body, nil)
	if err != nil {
		return "", err
	}
	return string(pt), nil
}

// PlainText is a no-op TokenCrypto for local development when no key is set.
// It logs nothing; tokens are stored plaintext. NEVER use in production.
type PlainText struct{}

func (PlainText) Encrypt(p string) ([]byte, error) { return []byte(p), nil }
func (PlainText) Decrypt(c []byte) (string, error) { return string(c), nil }
