package vault

import (
	"bytes"
	"errors"
	"io/fs"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestKeychainKey uses a keychain of its own, never the login keychain.
func TestKeychainKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.keychain-db")
	if out, err := exec.Command("security", "create-keychain", "-p", "test", path).CombinedOutput(); err != nil {
		t.Skipf("cannot create a keychain: %v: %s", err, out)
	}
	t.Cleanup(func() { exec.Command("security", "delete-keychain", path).Run() })
	if out, err := exec.Command("security", "unlock-keychain", "-p", "test", path).CombinedOutput(); err != nil {
		t.Fatalf("unlock the test keychain: %v: %s", err, out)
	}
	old := keychain
	keychain = path
	t.Cleanup(func() { keychain = old })

	dir, k := t.TempDir(), Keychain{}
	if _, err := k.Key(dir, false); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("key before one is made = %v, want ErrNotExist", err)
	}
	key, err := k.Key(dir, true)
	if err != nil || len(key) != KeySize {
		t.Fatalf("made key = %x, %v", key, err)
	}
	if again, err := k.Key(dir, true); err != nil || !bytes.Equal(again, key) {
		t.Errorf("second call = %x, %v; want the first key", again, err)
	}
	if _, err := k.Key(t.TempDir(), false); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("another state directory's key = %v, want ErrNotExist", err)
	}
	other := bytes.Repeat([]byte{9}, KeySize)
	if err := k.SaveKey(dir, other); err != nil {
		t.Fatal(err)
	}
	if got, err := k.Key(dir, false); err != nil || !bytes.Equal(got, other) {
		t.Errorf("key after saving another = %x, %v", got, err)
	}
}
