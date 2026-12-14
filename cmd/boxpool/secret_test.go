//go:build linux || darwin

package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"boxpool.run/boxpool/internal/client"
	"boxpool.run/boxpool/internal/daemon"
)

func TestSecretCmd(t *testing.T) {
	dir := testDaemon(t)
	if code, _, errOut := cli(t, dir, "sk-123\n", "secret", "set", "API_KEY"); code != 0 || errOut != "" {
		t.Fatalf("secret set = %d %q", code, errOut)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if v, err := client.New(dir).Secret(ctx, "API_KEY"); err != nil || string(v) != "sk-123" {
		t.Errorf("stored value = %q, %v; want sk-123, without the final newline", v, err)
	}
	if code, out, _ := cli(t, dir, "", "secret", "ls"); code != 0 || !strings.HasPrefix(out, "NAME      UPDATED\nAPI_KEY   ") || strings.Contains(out, "sk-123") {
		t.Errorf("secret ls = %d %q", code, out)
	}
	code, out, _ := cli(t, dir, "", "secret", "ls", "--json")
	var list []daemon.SecretInfo
	if err := json.Unmarshal([]byte(out), &list); code != 0 || err != nil || len(list) != 1 || list[0].Name != "API_KEY" || strings.Contains(out, "sk-123") {
		t.Errorf("secret ls --json = %d %s", code, out)
	}
	if code, _, errOut := cli(t, dir, "", "secret", "set", "EMPTY"); code != 1 || !strings.Contains(errOut, "empty") {
		t.Errorf("secret set with no value = %d %q", code, errOut)
	}
	if code, _, errOut := cli(t, dir, "", "secret", "rm", "API_KEY"); code != 0 || errOut != "" {
		t.Errorf("secret rm = %d %q", code, errOut)
	}
	if code, _, errOut := cli(t, dir, "", "secret", "rm", "API_KEY"); code != 1 || !strings.Contains(errOut, "secret API_KEY not found") {
		t.Errorf("second secret rm = %d %q", code, errOut)
	}
	for _, args := range [][]string{{"secret"}, {"secret", "set"}, {"secret", "set", "A", "B"}, {"secret", "rm"}, {"secret", "ls", "x"}, {"secret", "show", "A"},
		{"secret", "set", "--help"}, {"secret", "rm", "-h"}} { // help, not a secret called --help
		if code, _, _ := cli(t, dir, "", args...); code != 2 {
			t.Errorf("%v = %d, want 2", args, code)
		}
	}
}

func TestParseSecret(t *testing.T) {
	for _, tc := range []struct {
		spec, name, file string
		ok               bool
	}{
		{"API_KEY", "API_KEY", "", true},
		{"API_KEY:file=/run/secrets/key", "API_KEY", "/run/secrets/key", true},
		{"API_KEY:file=/run/secrets/a/key", "API_KEY", "/run/secrets/a/key", true},
		{"", "", "", false},
		{"API_KEY:", "", "", false},
		{"API_KEY:env", "", "", false},
		{"API_KEY:file=", "", "", false},
		{"API_KEY:file=/root/key", "", "", false},
		{"API_KEY:file=/run/secrets", "", "", false},
		{"API_KEY:file=/run/secrets/../key", "", "", false},
	} {
		name, file, err := parseSecret(tc.spec)
		if (err == nil) != tc.ok || name != tc.name || file != tc.file {
			t.Errorf("parseSecret(%q) = %q, %q, %v; want %q, %q, ok %v", tc.spec, name, file, err, tc.name, tc.file, tc.ok)
		}
	}
}
