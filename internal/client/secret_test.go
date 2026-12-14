package client

import (
	"archive/tar"
	"context"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestWriteSecretFile checks the tar a secret file is uploaded as: under
// /run, where every backend has a tmpfs, readable by root only.
func TestWriteSecretFile(t *testing.T) {
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Method+" "+r.URL.Path+" "+r.URL.Query().Get("path"))
		tr := tar.NewReader(r.Body)
		for {
			h, err := tr.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Error(err)
				break
			}
			b, _ := io.ReadAll(tr)
			got = append(got, fmt.Sprintf("%s %v %q", h.Name, fs.FileMode(h.Mode), b))
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	c := &Client{base: srv.URL, hc: srv.Client()}
	ctx := context.Background()
	if err := c.WriteSecretFile(ctx, "web", "/run/secrets/app/key", []byte("sk-123")); err != nil {
		t.Fatal(err)
	}
	want := `PUT /v1/sandboxes/web/files /run
secrets/ -rwx------ ""
secrets/app/ -rwx------ ""
secrets/app/key -r-------- "sk-123"`
	if strings.Join(got, "\n") != want {
		t.Errorf("upload:\n%s\nwant:\n%s", strings.Join(got, "\n"), want)
	}
	got = nil
	for _, path := range []string{"/run/secrets", "/run/secrets/", "/root/key", "/run/secrets/../key", "run/secrets/key"} {
		if err := c.WriteSecretFile(ctx, "web", path, []byte("v")); err == nil {
			t.Errorf("WriteSecretFile to %q succeeded", path)
		}
	}
	if len(got) != 0 {
		t.Errorf("refused paths still uploaded: %v", got)
	}
}
