package secretbox

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testRing(t *testing.T, active string, keys map[string]string) *Keyring {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"active": active, "keys": keys})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "keys.json")
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	ring, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return ring
}
func TestAuthenticatedEncryptionAndKeyRotation(t *testing.T) {
	old := base64.StdEncoding.EncodeToString([]byte(strings.Repeat("a", 32)))
	next := base64.StdEncoding.EncodeToString([]byte(strings.Repeat("b", 32)))
	ring := testRing(t, "one", map[string]string{"one": old})
	secret := "test-only-secret-value"
	first, err := ring.Seal(secret, "account:ak")
	if err != nil {
		t.Fatal(err)
	}
	second, err := ring.Seal(secret, "account:ak")
	if err != nil {
		t.Fatal(err)
	}
	if first == second || strings.Contains(first, secret) {
		t.Fatal("encryption lacks unique nonce or exposes plaintext")
	}
	if _, err := ring.Open(first, "other-account:ak"); err == nil {
		t.Fatal("account substitution accepted")
	}
	parts := strings.Split(first, ":")
	data, err := base64.StdEncoding.DecodeString(parts[2])
	if err != nil {
		t.Fatal(err)
	}
	data[len(data)-1] ^= 1
	if _, err := ring.Open("v1:one:"+base64.StdEncoding.EncodeToString(data), "account:ak"); err == nil {
		t.Fatal("tampering accepted")
	}
	rotated := testRing(t, "two", map[string]string{"one": old, "two": next})
	value, err := rotated.Open(first, "account:ak")
	if err != nil || value != secret {
		t.Fatal("rotation lost old data")
	}
	sealed, err := rotated.Seal(secret, "account:ak")
	if err != nil || !strings.HasPrefix(sealed, "v1:two:") {
		t.Fatal("new writes did not use active key")
	}
	for _, invalid := range []string{"", "v2:one:AA==", "v1:unknown:AA==", "v1:one:AA==", "v1:one:not-base64"} {
		if _, err := ring.Open(invalid, "account:ak"); err == nil {
			t.Fatal("invalid envelope accepted")
		}
	}
	var absent *Keyring
	if _, err := absent.Seal(secret, "id"); err == nil {
		t.Fatal("missing master key allowed writes")
	}
}
