// Package vault encrypts secrets at rest with AES-256-GCM, under a key kept
// apart from the state database: in the login keychain on macOS and in a
// file only its owner can read elsewhere (#58).
package vault

import (
	"crypto/aes"
	"crypto/cipher"
	"fmt"
)

// KeySize is the size of a vault key: AES-256.
const KeySize = 32

// Keys keeps vault keys, one per state directory. Default is where this OS
// keeps them; Files keeps them in the state directory everywhere.
type Keys interface {
	// Key returns the vault key for the state directory dir, making one
	// first if create is set and there is none. Without one it fails with
	// fs.ErrNotExist.
	Key(dir string, create bool) ([]byte, error)
	// SaveKey makes key the vault key for dir, replacing any.
	SaveKey(dir string, key []byte) error
}

// Seal encrypts value for the secret called name. The result starts with a
// random nonce, and authenticates the name too, so it cannot be moved to
// another name.
func Seal(key []byte, name string, value []byte) ([]byte, error) {
	aead, err := newAEAD(key)
	if err != nil {
		return nil, err
	}
	return aead.Seal(nil, nil, value, []byte(name)), nil
}

// Open decrypts what Seal returned for the secret called name. It fails if
// the sealed value was changed, or sealed for another name or key.
func Open(key []byte, name string, sealed []byte) ([]byte, error) {
	aead, err := newAEAD(key)
	if err != nil {
		return nil, err
	}
	value, err := aead.Open(nil, nil, sealed, []byte(name))
	if err != nil {
		return nil, fmt.Errorf("decrypt secret %s: %w", name, err)
	}
	return value, nil
}

func newAEAD(key []byte) (cipher.AEAD, error) {
	if len(key) != KeySize {
		return nil, fmt.Errorf("vault key is %d bytes, want %d", len(key), KeySize)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}
