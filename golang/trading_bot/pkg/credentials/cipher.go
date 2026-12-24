// Package credentials encrypts exchange credentials at rest. trading_api
// encrypts what a user submits; trading_bot decrypts it to call KuCoin. The key
// lives outside the database, so a database dump alone does not expose secrets.
package credentials

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
)

// ErrKeyVersion means the value was sealed with a different key version than
// this Cipher holds.
var ErrKeyVersion = errors.New("credentials: sealed with another key version")

// Cipher seals and opens values with AES-256-GCM. Sealed bytes are nonce || ciphertext.
type Cipher struct {
	aead    cipher.AEAD
	version int
}

// NewCipher takes a 32-byte key and the version number stored next to every
// value it seals, so keys can be rotated without a data migration.
func NewCipher(key []byte, version int) (*Cipher, error) {
	if len(key) != 32 {
		return nil, fmt.Errorf("credentials: key must be 32 bytes, got %d", len(key))
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("credentials: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("credentials: %w", err)
	}
	return &Cipher{aead: aead, version: version}, nil
}

// Version is the key version to store next to values this Cipher seals.
func (c *Cipher) Version() int { return c.version }

// Encrypt seals plaintext with a fresh random nonce.
func (c *Cipher) Encrypt(plaintext string) ([]byte, error) {
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("credentials: generating nonce: %w", err)
	}
	return c.aead.Seal(nonce, nonce, []byte(plaintext), nil), nil
}

// Decrypt opens a value sealed under keyVersion.
func (c *Cipher) Decrypt(sealed []byte, keyVersion int) (string, error) {
	if keyVersion != c.version {
		return "", fmt.Errorf("value has key version %d, cipher has %d: %w", keyVersion, c.version, ErrKeyVersion)
	}
	n := c.aead.NonceSize()
	if len(sealed) < n {
		return "", errors.New("credentials: sealed value too short")
	}
	plaintext, err := c.aead.Open(nil, sealed[:n], sealed[n:], nil)
	if err != nil {
		return "", fmt.Errorf("credentials: opening sealed value: %w", err)
	}
	return string(plaintext), nil
}
