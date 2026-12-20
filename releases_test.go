package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ch55secake/conflux/internal/overview"
)

func TestOverviewWithoutCheckout(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	// Include one duplicate, a second repository page, an organization-only
	// project, and a missing workflow directory at a historical tag.
	const gh = `#!/bin/sh
case "$*" in
  *user/orgs*) echo org ;;
  *owner=org*)
    echo '{"data":{"scope":{"repositories":{"nodes":[
      {"nameWithOwner":"org/app","config":{"text":"repository = \"org/app\""},"latestRelease":{"tagName":"v2.0.0","publishedAt":"2026-01-02T00:00:00Z"}},
      {"nameWithOwner":"org/new","config":{"text":"repository = \"org/new\""}}
    ]}}}}' ;;
  *cursor=more*)
    echo '{"data":{"scope":{"repositories":{"nodes":[
      {"nameWithOwner":"me/cli","config":{"text":"repository = \"me/cli\""},"latestRelease":{"tagName":"v1.0.0","publishedAt":"2026-01-01T00:00:00Z"}}
    ]}}},"errors":[{"type":"NOT_FOUND","path":["latestRelease","tagCommit","file"]}]}'
    exit 1 ;;
  *graphql*)
    echo '{"data":{"scope":{"repositories":{"pageInfo":{"hasNextPage":true,"endCursor":"more"},"nodes":[
      {"nameWithOwner":"org/new","config":{"text":"repository = \"org/new\""}},
      {"nameWithOwner":"me/unrelated"}
    ]}}}}' ;;
  *) exit 2 ;;
esac`
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte(gh), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("TERM", "xterm")
	t.Setenv("NO_COLOR", "")
	t.Setenv("CLICOLOR_FORCE", "1")
	var out, stderr bytes.Buffer
	call := func(want int, args ...string) string {
		t.Helper()
		out.Reset()
		stderr.Reset()
		if got := run(t.Context(), args, &out, &stderr, nil); got != want {
			t.Fatalf("%v: exit %d: %s %s", args, got, &out, &stderr)
		}
		return out.String()
	}
	for _, args := range [][]string{nil, {"status"}, {"releases"}} {
		text := call(0, args...)
		if !strings.Contains(text, "\x1b[") || !strings.Contains(text, "3 projects") || !strings.Contains(text, "No release") || stderr.Len() != 0 {
			t.Fatal(text, stderr.String())
		}
	}
	var rows []overview.Project
	if json.Unmarshal([]byte(call(0, "status", "--json")), &rows) != nil || len(rows) != 3 || rows[0].Tag != "v2.0.0" || rows[1].Repository != "me/cli" || rows[2].Tag != "" {
		t.Fatal(out.String())
	}
	if json.Unmarshal([]byte(call(0, "--owner", "org", "--json")), &rows) != nil || len(rows) != 2 {
		t.Fatal(out.String())
	}
	call(2, "status", "--config", "conflux.toml")
	call(2, "status", "--tag", "v1.0.0")
	if err := os.WriteFile("conflux.toml", []byte("invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	call(2, "status")
	call(0)
}
