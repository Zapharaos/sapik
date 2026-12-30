package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
)

// ErrNoKey is returned when a secret must be stored or read without auth.encryption_key.
var ErrNoKey = errors.New("auth.encryption_key is not set on the server")

// Cipher encrypts the few secrets that must be read back (authenticator
// secrets, SSO client secret) with AES-256-GCM. The zero value has no key.
type Cipher struct {
	aead cipher.AEAD
}

// NewCipher reads a key of 32 bytes in base64 ("" for none).
func NewCipher(key string) (Cipher, error) {
	if key == "" {
		return Cipher{}, nil
	}
	raw, err := base64.StdEncoding.DecodeString(key)
	if err != nil || len(raw) != 32 {
		return Cipher{}, errors.New("auth.encryption_key must be 32 bytes in base64 (openssl rand -base64 32)")
	}
	block, err := aes.NewCipher(raw)
	if err != nil {
		return Cipher{}, err
	}
	aead, err := cipher.NewGCM(block)
	return Cipher{aead}, err
}

// encrypt returns nonce||ciphertext. owner binds the value to where it is
// stored: copied elsewhere, it cannot be decrypted.
func (c Cipher) encrypt(plaintext, owner string) ([]byte, error) {
	if c.aead == nil {
		return nil, ErrNoKey
	}
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return c.aead.Seal(nonce, nonce, []byte(plaintext), []byte(owner)), nil
}

func (c Cipher) decrypt(data []byte, owner string) (string, error) {
	if c.aead == nil {
		return "", ErrNoKey
	}
	n := c.aead.NonceSize()
	if len(data) < n {
		return "", errors.New("corrupted secret")
	}
	plaintext, err := c.aead.Open(nil, data[:n], data[n:], []byte(owner))
	if err != nil {
		return "", errors.New("cannot decrypt a secret: auth.encryption_key changed?")
	}
	return string(plaintext), nil
}
