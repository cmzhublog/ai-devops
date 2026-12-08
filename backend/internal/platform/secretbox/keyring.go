// Package secretbox encrypts cloud secrets with an external, versioned keyring.
package secretbox

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"regexp"
	"strings"
)

var ErrUnavailable = errors.New("credential encryption unavailable")

type Keyring struct {
	active string
	keys   map[string]cipher.AEAD
}

// Load returns nil when storage is not configured; callers must fail closed on writes.
func Load(path string) (*Keyring, error) {
	if path == "" {
		return nil, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, ErrUnavailable
	}
	var config struct {
		Active string            `json:"active"`
		Keys   map[string]string `json:"keys"`
	}
	if json.Unmarshal(raw, &config) != nil {
		return nil, ErrUnavailable
	}
	ring := &Keyring{active: config.Active, keys: map[string]cipher.AEAD{}}
	for id, encoded := range config.Keys {
		key, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil || len(key) != 32 || !regexp.MustCompile(`^[a-zA-Z0-9_-]{1,40}$`).MatchString(id) {
			return nil, ErrUnavailable
		}
		block, err := aes.NewCipher(key)
		if err != nil {
			return nil, ErrUnavailable
		}
		aead, err := cipher.NewGCMWithRandomNonce(block)
		if err != nil {
			return nil, ErrUnavailable
		}
		ring.keys[id] = aead
	}
	if ring.keys[ring.active] == nil {
		return nil, ErrUnavailable
	}
	return ring, nil
}
func (k *Keyring) Seal(plain, binding string) (string, error) {
	if k == nil {
		return "", ErrUnavailable
	}
	sealed := k.keys[k.active].Seal(nil, nil, []byte(plain), []byte(binding))
	return "v1:" + k.active + ":" + base64.StdEncoding.EncodeToString(sealed), nil
}
func (k *Keyring) Open(envelope, binding string) (string, error) {
	parts := strings.Split(envelope, ":")
	if k == nil || len(parts) != 3 || parts[0] != "v1" || k.keys[parts[1]] == nil {
		return "", ErrUnavailable
	}
	sealed, err := base64.StdEncoding.DecodeString(parts[2])
	if err != nil {
		return "", ErrUnavailable
	}
	aead := k.keys[parts[1]]
	if len(sealed) < aead.Overhead() {
		return "", ErrUnavailable
	}
	plain, err := aead.Open(nil, nil, sealed, []byte(binding))
	if err != nil {
		return "", ErrUnavailable
	}
	return string(plain), nil
}
