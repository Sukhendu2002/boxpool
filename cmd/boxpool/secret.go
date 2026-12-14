package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"
	"time"
	"unicode/utf8"

	"golang.org/x/term"

	"boxpool.run/boxpool/internal/client"
)

const secretUsage = `Usage:
  boxpool secret set <name>
  boxpool secret ls [--json]
  boxpool secret rm <name>

Stores secrets such as API keys on the head, encrypted, and lists or deletes
them; ls never prints values. set reads the value from stdin, without echo
from a terminal, and drops a final newline. boxpool sh --secret <name> puts
a secret in a sandbox's environment, and --secret <name>:file=<path> in a
file in /run/secrets, in memory: never on the sandbox's disk or in its
snapshots.
`

func secretCmd(args []string) int {
	if len(args) > 0 {
		// A name never starts with a dash: --help is not a secret.
		named := len(args) == 2 && !strings.HasPrefix(args[1], "-")
		switch {
		case args[0] == "set" && named:
			return secretSet(args[1])
		case args[0] == "ls":
			return secretLs(args[1:])
		case args[0] == "rm" && named:
			return secretRm(args[1])
		}
	}
	fmt.Fprint(os.Stderr, secretUsage)
	return 2
}

func secretSet(name string) int {
	ctx := context.Background()
	c, ok := connect(ctx, "secret set")
	if !ok {
		return 1
	}
	value, err := readSecret(os.Stdin, name)
	if err == nil {
		err = c.SetSecret(ctx, name, value)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "boxpool secret set: %v\n", err)
		return 1
	}
	return 0
}

// readSecret reads a secret's value from in: without echo from a terminal,
// otherwise all of it, without one final newline.
func readSecret(in *os.File, name string) ([]byte, error) {
	if term.IsTerminal(int(in.Fd())) {
		fmt.Fprintf(os.Stderr, "value of %s: ", name)
		v, err := term.ReadPassword(int(in.Fd()))
		fmt.Fprintln(os.Stderr)
		return v, err
	}
	v, err := io.ReadAll(io.LimitReader(in, 1<<20)) // the head refuses what is too long
	v = bytes.TrimSuffix(bytes.TrimSuffix(v, []byte("\n")), []byte("\r"))
	return v, err
}

func secretLs(args []string) int {
	fs := flag.NewFlagSet("secret ls", flag.ContinueOnError)
	fs.Usage = func() { fmt.Fprint(os.Stderr, secretUsage, "\nFlags:\n"); fs.PrintDefaults() }
	asJSON := fs.Bool("json", false, "print a JSON array instead of a table")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 0 {
		fs.Usage()
		return 2
	}
	ctx := context.Background()
	c, ok := connect(ctx, "secret ls")
	if !ok {
		return 1
	}
	list, err := c.ListSecrets(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "boxpool secret ls: %v\n", err)
		return 1
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		enc.Encode(list)
		return 0
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
	fmt.Fprintln(tw, "NAME\tUPDATED")
	for _, sec := range list {
		fmt.Fprintf(tw, "%s\t%s ago\n", sec.Name, age(time.Since(sec.UpdatedAt)))
	}
	tw.Flush()
	return 0
}

func secretRm(name string) int {
	ctx := context.Background()
	c, ok := connect(ctx, "secret rm")
	if !ok {
		return 1
	}
	if err := c.RemoveSecret(ctx, name); err != nil {
		fmt.Fprintf(os.Stderr, "boxpool secret rm: %v\n", err)
		return 1
	}
	return 0
}

// repeated collects every value of a flag given more than once.
type repeated []string

func (r *repeated) String() string     { return strings.Join(*r, ",") }
func (r *repeated) Set(v string) error { *r = append(*r, v); return nil }

// parseSecret parses a --secret value: NAME, for an environment variable,
// or NAME:file=PATH, for a file in client.SecretDir.
func parseSecret(spec string) (name, file string, err error) {
	name, rest, hasFile := strings.Cut(spec, ":")
	if name == "" {
		return "", "", errors.New("--secret needs a secret's name")
	}
	if !hasFile {
		return name, "", nil
	}
	file, ok := strings.CutPrefix(rest, "file=")
	if !ok {
		return "", "", fmt.Errorf("--secret %s: use NAME or NAME:file=PATH", spec)
	}
	if err := client.CheckSecretFile(file); err != nil {
		return "", "", err
	}
	return name, file, nil
}

// fetchSecrets reads the secrets specs name from the head, and returns the
// environment variables and the files to put in the sandbox.
func fetchSecrets(ctx context.Context, c *client.Client, specs []string) (env []string, files map[string][]byte, err error) {
	files = map[string][]byte{}
	for _, spec := range specs {
		name, file, _ := parseSecret(spec) // checked with the flags
		value, err := c.Secret(ctx, name)
		if err != nil {
			return nil, nil, err
		}
		if file != "" {
			files[file] = value
			continue
		}
		if !utf8.Valid(value) || bytes.IndexByte(value, 0) >= 0 {
			return nil, nil, fmt.Errorf("secret %s is not text, so it cannot be an environment variable: use --secret %s:file=%s/%s", name, name, client.SecretDir, name)
		}
		env = append(env, name+"="+string(value))
	}
	return env, files, nil
}
