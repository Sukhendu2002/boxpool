package main

import (
	"os"
	"regexp"
	"slices"
	"testing"
)

// TestCommandsMapToEndpoints checks that every command that calls the
// daemon is listed in the x-cli of an operation in api/openapi.yaml.
func TestCommandsMapToEndpoints(t *testing.T) {
	spec, err := os.ReadFile("../../api/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	local := []string{"daemon", "doctor", "down", "logout", "skills"} // no API call
	commands := regexp.MustCompile(`(?m)^  ([a-z]+) {2,}`).FindAllStringSubmatch(usage, -1)
	if len(commands) < 20 {
		t.Fatalf("found only %d commands in the usage", len(commands))
	}
	for _, m := range commands {
		if !slices.Contains(local, m[1]) && !regexp.MustCompile(`(?m)^ +x-cli: .*\bboxpool `+m[1]+`\b`).Match(spec) {
			t.Errorf("no operation in api/openapi.yaml has boxpool %s in its x-cli", m[1])
		}
	}
}
