package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestDiscovery(t *testing.T) {
	for file, pattern := range map[string]string{"go.mod": "{os}", "Cargo.toml": "{triple}", "Package.swift": ".dmg"} {
		t.Run(file, func(t *testing.T) {
			t.Chdir(t.TempDir())
			if e := os.WriteFile(file, nil, 0600); e != nil {
				t.Fatal(e)
			}
			var b bytes.Buffer
			args := []string{"--repo", "a/app"}
			if e := initialize(append(args, "--dry-run"), &b); e != nil || !strings.Contains(b.String(), pattern) {
				t.Fatal(b.String(), e)
			}
			if e := initialize(args, &b); e != nil {
				t.Fatal(e)
			}
			if initialize(args, &b) == nil {
				t.Fatal("overwritten")
			}
		})
	}
}
