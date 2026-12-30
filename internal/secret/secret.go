// Package secret encrypts what the database must not show, and makes random values.
package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
)

const keySize = 32

// Box seals values with a key that is stored outside of the database.
type Box struct{ aead cipher.AEAD }

// NewKey returns a random key for a Box.
func NewKey() []byte {
	key := make([]byte, keySize)
	rand.Read(key)
	return key
}

// NewBox returns a box for the key.
func NewBox(key []byte) (*Box, error) {
	if len(key) != keySize {
		return nil, errors.New("the master key is damaged")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	return &Box{aead}, err
}

// OpenKeyFile reads the master key, and creates it on the first start.
func OpenKeyFile(path string) ([]byte, error) {
	key, err := os.ReadFile(path)
	if err == nil {
		return key, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	key = NewKey()
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	_, err = f.Write(key)
	return key, errors.Join(err, f.Sync(), f.Close())
}

// Seal encrypts a value as JSON. The context ties it to one place, so that a
// sealed value cannot be moved to another row.
func (b *Box) Seal(context string, value any) (string, error) {
	plain, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	//nolint:gosec // This cipher makes a random nonce itself and accepts none.
	return base64.StdEncoding.EncodeToString(b.aead.Seal(nil, nil, plain, []byte(context))), nil
}

// Open decrypts a value that Seal has written for the same context.
func (b *Box) Open(context, sealed string, into any) error {
	raw, err := base64.StdEncoding.DecodeString(sealed)
	if err != nil {
		return err
	}
	plain, err := b.aead.Open(nil, nil, raw, []byte(context))
	if err != nil {
		return fmt.Errorf("a stored secret cannot be opened: %w", err)
	}
	return json.Unmarshal(plain, into)
}

// Token returns random text with the given number of random bytes, safe for URLs.
func Token(bytes int) string {
	raw := make([]byte, bytes)
	rand.Read(raw)
	return base64.RawURLEncoding.EncodeToString(raw)
}

// letters avoid characters that look alike.
const letters = "abcdefghijkmnpqrstuvwxyz23456789"

// Word returns random lower-case letters and digits.
func Word(length int) string {
	raw := make([]byte, length)
	rand.Read(raw)
	for i, b := range raw {
		raw[i] = letters[b&31]
	}
	return string(raw)
}

// Hash returns the SHA-256 of a random token, for lookups in the database.
func Hash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
