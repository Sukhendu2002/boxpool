package vault

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// keyName is the key file in the state directory.
const keyName = "vault.key"

// Files keeps each state directory's vault key in a file there, which only
// its owner (root, on Linux) may read. Key refuses a key file others can
// read.
type Files struct{}

func (Files) Key(dir string, create bool) ([]byte, error) {
	path := filepath.Join(dir, keyName)
	key, err := readKey(path)
	if !create || !errors.Is(err, fs.ErrNotExist) {
		return key, err
	}
	key = make([]byte, KeySize)
	rand.Read(key)
	tmp, err := writeTemp(dir, key)
	if err != nil {
		return nil, err
	}
	defer os.Remove(tmp)
	// Link, unlike rename, never replaces a key someone else just made.
	if err := os.Link(tmp, path); errors.Is(err, fs.ErrExist) {
		return readKey(path)
	} else if err != nil {
		return nil, err
	}
	return key, nil
}

func (Files) SaveKey(dir string, key []byte) error {
	tmp, err := writeTemp(dir, key)
	if err != nil {
		return err
	}
	if err := os.Rename(tmp, filepath.Join(dir, keyName)); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// writeTemp writes key to a new file in dir that only its owner can read,
// so a crash never leaves a partial key file.
func writeTemp(dir string, key []byte) (string, error) {
	f, err := os.CreateTemp(dir, "."+keyName+"-")
	if err != nil {
		return "", err
	}
	_, err = f.Write(key)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

func readKey(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if fi.Mode().Perm()&0077 != 0 {
		return nil, fmt.Errorf("vault key %s can be read by others (mode %v): run chmod 600 on it", path, fi.Mode().Perm())
	}
	key, err := io.ReadAll(io.LimitReader(f, KeySize+1))
	if err == nil && len(key) != KeySize {
		err = fmt.Errorf("vault key %s is not %d bytes", path, KeySize)
	}
	return key, err
}
