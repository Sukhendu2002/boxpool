package vault

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestFileKey(t *testing.T) {
	dir, k := t.TempDir(), Files{}
	path := filepath.Join(dir, "vault.key")
	if _, err := k.Key(dir, false); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("key before one is made = %v, want ErrNotExist", err)
	}
	key, err := k.Key(dir, true)
	if err != nil || len(key) != KeySize {
		t.Fatalf("made key = %x, %v", key, err)
	}
	if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != 0600 {
		t.Errorf("key file = %v, %v; want mode 0600", fi, err)
	}
	if again, err := k.Key(dir, true); err != nil || !bytes.Equal(again, key) {
		t.Errorf("second call = %x, %v; want the first key", again, err)
	}
	other := bytes.Repeat([]byte{9}, KeySize)
	if err := k.SaveKey(dir, other); err != nil {
		t.Fatal(err)
	}
	if got, err := k.Key(dir, false); err != nil || !bytes.Equal(got, other) {
		t.Errorf("key after saving another = %x, %v", got, err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("state directory has %d entries, want only the key file", len(entries))
	}
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := k.Key(dir, false); err == nil {
		t.Error("a key file others can read was used")
	}
}
