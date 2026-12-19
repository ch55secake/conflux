package release

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProposalLifecycle(t *testing.T) {
	s, git := repository(t)
	put := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(s.Dir, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	manifest := "[package]\nname = \"cli\"\nversion = \"0.10.1\"\n"
	lock := "version = 4\n[[package]]\nname = \"cli\"\nversion = \"0.10.1\"\n[[package]]\nname = \"dependency\"\nversion = \"0.10.1\"\nsource = \"registry\"\n"
	put("Cargo.toml", manifest)
	put("Cargo.lock", lock)
	put("CHANGELOG.md", "# Changelog\n\n## [0.10.1](link)\n\nOlder release.\n")
	git("add", ".")
	git("commit", "-m", "feat: already published")
	git("tag", "v0.10.1")
	git("commit", "--allow-empty", "-m", "ci: switch publisher")
	plan := func(write bool) Proposal {
		t.Helper()
		p, err := Propose(t.Context(), s.Dir, "org/cli", true, write)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	if p := plan(false); p.Action != "none" {
		t.Fatal(p)
	}
	git("commit", "--allow-empty", "-m", "fix: retry downloads")
	if p := plan(false); p.Action != "propose" || p.Tag != "v0.10.2" || git("status", "--porcelain") != "" {
		t.Fatal(p)
	}
	git("commit", "--allow-empty", "-m", "feat(cli): show progress")
	git("switch", "-c", "automation/conflux-release")
	p := plan(true)
	if p.Tag != "v0.11.0" || strings.Contains(p.Notes, "already published") || !strings.Contains(p.Notes, "show progress") || !strings.Contains(p.Notes, "retry downloads") {
		t.Fatal(p)
	}
	if b, _ := readRegular(s.Dir, "Cargo.lock"); b != strings.Replace(lock, "0.10.1", "0.11.0", 1) {
		t.Fatal(b)
	}
	if _, err := Propose(t.Context(), s.Dir, "org/cli", true, false); err == nil {
		t.Fatal("uncommitted edits are not approved")
	}
	git("commit", "-am", "chore(release): v0.11.0")
	git("switch", "main")
	git("merge", "--no-ff", "automation/conflux-release", "-m", "Merge pull request #7")
	if approved := plan(false); approved.Action != "publish" || approved.Tag != p.Tag || approved.Notes != p.Notes {
		t.Fatal(approved)
	}
	put("Cargo.lock", lock)
	if _, err := Propose(t.Context(), s.Dir, "org/cli", true, false); err == nil {
		t.Fatal("accepted stale lockfile")
	}
	git("restore", "Cargo.lock")
	git("tag", "v0.11.0")
	if p := plan(true); p.Action != "none" {
		t.Fatal(p)
	}
}

func TestBreakingAndInitialProposals(t *testing.T) {
	s, git := repository(t)
	git("commit", "--allow-empty", "-m", "feat: initial CLI")
	p, err := Propose(t.Context(), s.Dir, "org/app", false, true)
	if err != nil || p.Tag != "v1.0.0" {
		t.Fatal(p, err)
	}
	git("add", "CHANGELOG.md")
	git("commit", "-m", "chore: release 1.0.0")
	git("tag", "v1.0.0")
	git("commit", "--allow-empty", "-m", "feat: change flags", "-m", "BREAKING CHANGE: use --target")
	p, err = Propose(t.Context(), s.Dir, "org/app", false, true)
	if err != nil || p.Tag != "v2.0.0" || !strings.Contains(p.Notes, "use --target") {
		t.Fatal(p, err)
	}
	git("commit", "-am", "chore(release): v2.0.0")
	git("commit", "--allow-empty", "-m", "fix: another change")
	if _, err := Propose(t.Context(), s.Dir, "org/app", false, false); err == nil {
		t.Fatal("accepted stale proposal")
	}
	if level, _ := changes("fix(api)!: remove old route", true); level != 2 {
		t.Fatal(level)
	}
}
