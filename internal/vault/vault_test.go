package vault

import (
	"bytes"
	"testing"
)

var testKey = bytes.Repeat([]byte{7}, KeySize)

func TestSealOpen(t *testing.T) {
	sealed, err := Seal(testKey, "API_KEY", []byte("sk-123"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, []byte("sk-123")) {
		t.Errorf("sealed value %x contains the plaintext", sealed)
	}
	if got, err := Open(testKey, "API_KEY", sealed); err != nil || string(got) != "sk-123" {
		t.Errorf("Open = %q, %v; want sk-123", got, err)
	}
	again, _ := Seal(testKey, "API_KEY", []byte("sk-123"))
	if bytes.Equal(again, sealed) {
		t.Error("sealing the same value twice gave the same bytes: the nonce is reused")
	}
}

func TestOpenRefuses(t *testing.T) {
	sealed, err := Seal(testKey, "API_KEY", []byte("sk-123"))
	if err != nil {
		t.Fatal(err)
	}
	tampered := bytes.Clone(sealed)
	tampered[len(tampered)-1] ^= 1
	for _, tc := range []struct {
		what   string
		key    []byte
		name   string
		sealed []byte
	}{
		{"a changed byte", testKey, "API_KEY", tampered},
		{"another secret's name", testKey, "OTHER_KEY", sealed},
		{"another key", bytes.Repeat([]byte{8}, KeySize), "API_KEY", sealed},
		{"a truncated value", testKey, "API_KEY", sealed[:len(sealed)/2]},
		{"a short key", testKey[:16], "API_KEY", sealed},
	} {
		if got, err := Open(tc.key, tc.name, tc.sealed); err == nil {
			t.Errorf("Open with %s = %q, want an error", tc.what, got)
		}
	}
}
