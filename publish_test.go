package main

import (
	"io"
	"os"
	"strings"
	"testing"
)

func TestNativePublishPreview(t *testing.T) {
	t.Chdir(t.TempDir())
	write := func(path, body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir("dist", 0700); err != nil {
		t.Fatal(err)
	}
	cfg := `repository="org/app"
[artifacts]
checksums="SHA256SUMS"
files={ app="app-{version}.dmg", cli="cli-{version}" }
`
	write("conflux.toml", cfg)
	args := []string{"--tag", "v1.2.3-rc.1", "--commit", strings.Repeat("a", 40), "--repo", "org/app"}
	check := func(ok bool, flags ...string) {
		t.Helper()
		err := publish(t.Context(), append(args, flags...), io.Discard)
		if ok != (err == nil) {
			t.Fatalf("want success=%v: %v", ok, err)
		}
	}
	write("dist/app-1.2.3-rc.1.dmg", "app")
	check(false)
	write("dist/cli-1.2.3-rc.1", "cli")
	check(false, "--repo", "org/other")
	write("conflux.toml", strings.Replace(cfg, `checksums="SHA256SUMS"`, "github_digests=true", 1))
	check(true)
	if _, err := os.Stat("dist/SHA256SUMS"); !os.IsNotExist(err) {
		t.Fatal("digest-only handoff changed the asset list")
	}
	write("conflux.toml", cfg)
	check(true)
	check(true)
	write("dist/SHA256SUMS.sig", "signature")
	check(false)
	write("conflux.toml", cfg+"signature=\"SHA256SUMS.sig\"\n")
	check(true)
	write("dist/cli-1.2.3-rc.1", "changed")
	check(false)
	check(false, "--tag", "v1.2.3/invalid", "--source-only")
	write("CHANGELOG.md", "# Changelog\n\n## [1.2.3](link)\n\n### Features\n\n- first\n")
	check(false, "--source-only", "--changelog")
	check(true, "--tag", "v1.2.3", "--source-only", "--changelog")
}
