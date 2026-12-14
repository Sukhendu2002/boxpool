package client

import (
	"archive/tar"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"boxpool.run/boxpool/internal/daemon"
)

// SetSecret stores value as the secret called name on the head.
func (c *Client) SetSecret(ctx context.Context, name string, value []byte) error {
	resp, err := c.send(ctx, http.MethodPut, "/v1/secrets/"+url.PathEscape(name), "application/octet-stream", bytes.NewReader(value))
	if err != nil {
		return err
	}
	return resp.Body.Close()
}

// ListSecrets returns the head's secrets, without their values.
func (c *Client) ListSecrets(ctx context.Context) ([]daemon.SecretInfo, error) {
	var list []daemon.SecretInfo
	err := c.get(ctx, "/v1/secrets", &list)
	return list, err
}

// Secret returns the value of the secret called name. The head records the
// read in its audit log.
func (c *Client) Secret(ctx context.Context, name string) ([]byte, error) {
	resp, err := c.send(ctx, http.MethodGet, "/v1/secrets/"+url.PathEscape(name), "", nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(resp.Body)
}

// RemoveSecret deletes the secret called name.
func (c *Client) RemoveSecret(ctx context.Context, name string) error {
	resp, err := c.send(ctx, http.MethodDelete, "/v1/secrets/"+url.PathEscape(name), "", nil)
	if err != nil {
		return err
	}
	return resp.Body.Close()
}

// SecretDir holds secret files in a sandbox. /run is a tmpfs on every
// backend, so they never reach the sandbox's disk or its snapshots.
const SecretDir = "/run/secrets"

// CheckSecretFile returns an error unless file is a clean path in
// SecretDir.
func CheckSecretFile(file string) error {
	if rel, ok := strings.CutPrefix(file, SecretDir+"/"); !ok || rel == "" || path.Clean(file) != file {
		return fmt.Errorf("secret file %q must be a path in %s", file, SecretDir)
	}
	return nil
}

// WriteSecretFile writes value to file, a path in SecretDir, in the named
// sandbox, replacing any. The file and the directories it needs in
// SecretDir are readable by root only.
func (c *Client) WriteSecretFile(ctx context.Context, sandbox, file string, value []byte) error {
	if err := CheckSecretFile(file); err != nil {
		return err
	}
	var b bytes.Buffer
	tw := tar.NewWriter(&b)
	now := time.Now()
	dirs := strings.Split(strings.TrimPrefix(path.Dir(file), "/run/"), "/")
	for i := range dirs {
		tw.WriteHeader(&tar.Header{Name: strings.Join(dirs[:i+1], "/") + "/", Typeflag: tar.TypeDir, Mode: 0700, ModTime: now})
	}
	tw.WriteHeader(&tar.Header{Name: strings.TrimPrefix(file, "/run/"), Typeflag: tar.TypeReg, Mode: 0400, Size: int64(len(value)), ModTime: now})
	tw.Write(value)
	if err := tw.Close(); err != nil {
		return err
	}
	return c.Upload(ctx, sandbox, path.Dir(SecretDir), &b)
}
