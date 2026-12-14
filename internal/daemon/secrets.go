package daemon

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"regexp"
	"time"

	"boxpool.run/boxpool/internal/store"
	"boxpool.run/boxpool/internal/vault"
)

// SecretInfo is a secret as GET /v1/secrets lists it, never with its value.
type SecretInfo struct {
	Name      string    `json:"name"`
	UpdatedAt time.Time `json:"updated_at"`
}

// validSecretName keeps names usable as environment variable names, which
// boxpool sh --secret sets.
var validSecretName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,127}$`).MatchString

// maxSecret bounds a secret's value.
const maxSecret = 64 << 10

func (s *server) listSecrets(w http.ResponseWriter, r *http.Request) {
	s.poolMu.Lock()
	defer s.poolMu.Unlock()
	if !s.notJoined(w, "manage secrets on the head") {
		return
	}
	list, err := s.st.ListSecrets(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	out := []SecretInfo{}
	for _, sec := range list {
		out = append(out, SecretInfo{Name: sec.Name, UpdatedAt: sec.UpdatedAt})
	}
	writeJSON(w, out)
}

// setSecret seals the request body with the vault key, made first if this
// head has none, and stores it as the secret in the path, replacing any.
func (s *server) setSecret(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !validSecretName(name) {
		writeError(w, http.StatusBadRequest, fmt.Errorf("invalid secret name %q: use up to 128 letters, digits and underscores, not starting with a digit, as in an environment variable", name))
		return
	}
	value, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxSecret))
	if err == nil && len(value) == 0 {
		err = errors.New("the value is empty")
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("secret %s: %w", name, err))
		return
	}
	s.poolMu.Lock()
	defer s.poolMu.Unlock()
	if !s.notJoined(w, "manage secrets on the head") {
		return
	}
	key, err := s.keys.Key(s.info.StateDir, true)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	sealed, err := vault.Seal(key, name, value)
	if err == nil {
		err = s.apply(r.Context(), command{Op: "secret", Secret: &store.Secret{Name: name, Value: sealed, UpdatedAt: time.Now().UTC()}})
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// getSecret answers the value of the secret in the path. The audit
// middleware records the read before the value leaves.
func (s *server) getSecret(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	s.poolMu.Lock()
	defer s.poolMu.Unlock()
	if !s.notJoined(w, "manage secrets on the head") {
		return
	}
	sec, err := s.st.GetSecret(r.Context(), name)
	if errors.Is(err, store.ErrSecretNotFound) {
		writeError(w, http.StatusNotFound, fmt.Errorf("secret %s not found", name))
		return
	}
	var key, value []byte
	if err == nil {
		key, err = s.keys.Key(s.info.StateDir, false)
	}
	if errors.Is(err, fs.ErrNotExist) {
		err = fmt.Errorf("this head has secrets but not the vault key that seals them: %w", err)
	}
	if err == nil {
		value, err = vault.Open(key, name, sec.Value)
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(value)
}

func (s *server) removeSecret(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	s.poolMu.Lock()
	defer s.poolMu.Unlock()
	if !s.notJoined(w, "manage secrets on the head") {
		return
	}
	err := s.apply(r.Context(), command{Op: "secret.rm", Secret: &store.Secret{Name: name}})
	if errors.Is(err, store.ErrSecretNotFound) {
		writeError(w, http.StatusNotFound, fmt.Errorf("secret %s not found", name))
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
