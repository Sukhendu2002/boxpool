package vault

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os/exec"
	"path/filepath"
	"strings"
)

// service names vault keys in the keychain. The account is a hash of the
// state directory, so daemons with their own directories have their own
// keys. Going through /usr/bin/security keeps its signature, not this
// binary's, on the item's access list: a new boxpool reads it unprompted.
const service = "run.boxpool.vault"

// keychain, if set, is the keychain file to use instead of the login
// keychain; tests set it.
var keychain string

// Default keeps vault keys in the login keychain.
var Default Keys = Keychain{}

// Keychain keeps each state directory's vault key in the login keychain.
type Keychain struct{}

func (k Keychain) Key(dir string, create bool) ([]byte, error) {
	out, err := security("find-generic-password", "-s", service, "-a", account(dir), "-w")
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 44 { // errSecItemNotFound
		if !create {
			return nil, fmt.Errorf("no vault key in the keychain: %w", fs.ErrNotExist)
		}
		key := make([]byte, KeySize)
		rand.Read(key)
		return key, k.SaveKey(dir, key)
	}
	if err != nil {
		return nil, fmt.Errorf("read the vault key from the keychain: %w", err)
	}
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(out)))
	if err != nil || len(key) != KeySize {
		return nil, errors.New("the vault key in the keychain is not a key")
	}
	return key, nil
}

// SaveKey has security read the command on stdin, so the key never shows
// in the process list.
func (k Keychain) SaveKey(dir string, key []byte) error {
	cmd := exec.Command("security", "-i")
	cmd.Stdin = strings.NewReader(fmt.Sprintf("add-generic-password -U -s %s -a %s -w %s %s\n",
		service, account(dir), base64.StdEncoding.EncodeToString(key), keychain))
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("store the vault key in the keychain: %w: %s", err, out)
	}
	// security -i exits 0 when a command fails, so read the key back.
	got, err := k.Key(dir, false)
	if err == nil && !bytes.Equal(got, key) {
		err = errors.New("it holds another key")
	}
	if err != nil {
		return fmt.Errorf("store the vault key in the keychain: %w", err)
	}
	return nil
}

func security(args ...string) ([]byte, error) {
	if keychain != "" {
		args = append(args, keychain)
	}
	out, err := exec.Command("security", args...).Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) && len(exit.Stderr) > 0 {
		err = fmt.Errorf("%w: %s", err, bytes.TrimSpace(exit.Stderr))
	}
	return out, err
}

func account(dir string) string {
	abs, err := filepath.Abs(dir)
	if err != nil {
		abs = dir
	}
	sum := sha256.Sum256([]byte(abs))
	return hex.EncodeToString(sum[:16])
}
