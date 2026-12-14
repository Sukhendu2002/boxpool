package daemon

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestSecrets: a secret is stored sealed, listed without its value, read
// back whole with an audit event, and removed.
func TestSecrets(t *testing.T) {
	srv, s := machine(t, "linux")
	if code, body := send(t, srv, "PUT", "/v1/secrets/API_KEY", "sk-123"); code != http.StatusNoContent {
		t.Fatalf("set = %d %s", code, body)
	}
	if code, body := send(t, srv, "GET", "/v1/secrets", ""); code != http.StatusOK || !strings.Contains(body, `"name":"API_KEY"`) || strings.Contains(body, "sk-123") {
		t.Errorf("list = %d %s; want the name and no value", code, body)
	}
	if code, body := send(t, srv, "GET", "/v1/secrets/API_KEY", ""); code != http.StatusOK || body != "sk-123" {
		t.Errorf("read = %d %q, want sk-123", code, body)
	}
	for _, f := range []string{StoreName, StoreName + "-wal"} {
		if b, _ := os.ReadFile(filepath.Join(s.info.StateDir, f)); bytes.Contains(b, []byte("sk-123")) {
			t.Errorf("%s holds the plain value", f)
		}
	}
	_, audit := send(t, srv, "GET", "/v1/audit", "")
	for _, action := range []string{"secret.set", "secret.read"} {
		if !strings.Contains(audit, `"action":"`+action+`","target":"API_KEY"`) {
			t.Errorf("audit log %s has no %s of API_KEY", audit, action)
		}
	}
	if code, body := send(t, srv, "DELETE", "/v1/secrets/API_KEY", ""); code != http.StatusNoContent {
		t.Errorf("remove = %d %s", code, body)
	}
	if code, body := send(t, srv, "GET", "/v1/secrets/API_KEY", ""); code != http.StatusNotFound {
		t.Errorf("read after remove = %d %s, want 404", code, body)
	}
	if code, body := send(t, srv, "DELETE", "/v1/secrets/API_KEY", ""); code != http.StatusNotFound {
		t.Errorf("second remove = %d %s, want 404", code, body)
	}
}

func TestSecretInvalid(t *testing.T) {
	srv, _ := machine(t, "linux")
	for _, tc := range []struct{ name, value string }{
		{"1KEY", "v"},
		{"BAD-NAME", "v"},
		{strings.Repeat("A", 129), "v"},
		{"EMPTY", ""},
		{"HUGE", strings.Repeat("x", 64<<10+1)},
	} {
		if code, body := send(t, srv, "PUT", "/v1/secrets/"+tc.name, tc.value); code != http.StatusBadRequest {
			t.Errorf("set %.10s with %d bytes = %d %s, want 400", tc.name, len(tc.value), code, body)
		}
	}
}
