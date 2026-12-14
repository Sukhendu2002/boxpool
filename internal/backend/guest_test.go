package backend

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestGuestReady(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, "fresh")
	if err := os.WriteFile(marker, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := GuestReady(dir); err == nil {
		t.Fatal("uninitialized guest is accessible")
	}
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	if err := GuestReady(dir); err != nil {
		t.Fatal(err)
	}
}

func TestGuestIdentity(t *testing.T) {
	dir := t.TempDir()
	script := configureGuest
	for _, path := range []string{"/proc/sys/kernel/hostname", "/etc/hostname", "/etc/machine-id", "/etc/hosts", "/var/lib/dbus/machine-id"} {
		replacement := filepath.Join(dir, strings.ReplaceAll(path, "/", "-"))
		script = strings.ReplaceAll(script, path, replacement)
		if err := os.WriteFile(replacement, []byte("old"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	name := "literal; not-a-command"
	machineID := "1234567890abcdef1234567890abcdef"
	// A restore sets the clock and reseeds the RNG: keep that off the host.
	stubs := t.TempDir()
	for _, cmd := range []string{"date", "perl"} {
		if err := os.WriteFile(filepath.Join(stubs, cmd), []byte("#!/bin/sh\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	run := func(fresh, restore string) {
		t.Helper()
		cmd := exec.Command("sh", "-eu", "-c", script, "sh", name, machineID, fresh, restore, "", "", "", "", "", "")
		cmd.Env = append(os.Environ(), "PATH="+stubs+string(os.PathListSeparator)+os.Getenv("PATH"))
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("guest setup: %v: %s", err, out)
		}
	}
	run("1", "0")
	for _, tc := range []struct{ file, want string }{
		{"-proc-sys-kernel-hostname", name + "\n"}, {"-etc-hostname", name + "\n"},
		{"-etc-machine-id", machineID + "\n"}, {"-var-lib-dbus-machine-id", machineID + "\n"},
	} {
		path := filepath.Join(dir, tc.file)
		if got, err := os.ReadFile(path); err != nil || string(got) != tc.want {
			t.Fatalf("%s: %q, %v", path, got, err)
		}
		if err := os.WriteFile(path, []byte("user identity"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	// The kernel names a cold-booted guest after its IP address, and the
	// image's init does not read /etc/hostname.
	kernel, etc := filepath.Join(dir, "-proc-sys-kernel-hostname"), filepath.Join(dir, "-etc-hostname")
	for _, tc := range []struct{ restore, etc, want string }{
		{"0", name + "\n", name + "\n"},
		{"1", name + "\n", "10.200.0.6"}, // a resumed guest keeps its running name
		{"0", "\n", "10.200.0.6"},
		{"0", "", "10.200.0.6"}, // no /etc/hostname
	} {
		if err := os.WriteFile(kernel, []byte("10.200.0.6"), 0600); err != nil {
			t.Fatal(err)
		}
		os.Remove(etc)
		if tc.etc != "" {
			if err := os.WriteFile(etc, []byte(tc.etc), 0600); err != nil {
				t.Fatal(err)
			}
		}
		run("0", tc.restore)
		if got, _ := os.ReadFile(kernel); string(got) != tc.want {
			t.Errorf("restore %s, /etc/hostname %q: kernel hostname %q, want %q", tc.restore, tc.etc, got, tc.want)
		}
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "-etc-machine-id")); string(got) != "user identity" {
		t.Fatal("restart overwrote existing identity")
	}
}
