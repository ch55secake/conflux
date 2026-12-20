package main

import (
	"flag"
	"fmt"
	"github.com/ch55secake/conflux/internal/observe"
	"io"
	"os"
	"os/exec"
	"strings"
)

func initialize(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	dry := fs.Bool("dry-run", false, "print suggested configuration")
	repo := fs.String("repo", "", "owner/repo")
	if e := parseFlags(fs, args, out); e != nil {
		return e
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("%w: unexpected arguments; run conflux init --help", errUsage)
	}
	if *repo == "" {
		b, e := exec.Command("git", "remote", "get-url", "origin").Output()
		if e != nil {
			return e
		}
		*repo = strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(string(b)), "git@github.com:"), "https://github.com/"), ".git")
	}
	_, name, _ := strings.Cut(*repo, "/")
	if name == "" {
		return fmt.Errorf("expected owner/repository")
	}
	workflow, _ := os.ReadFile(".github/workflows/release.yml")
	exists := func(n string) bool { _, e := os.Stat(n); return e == nil }
	archive, sums := name+"_{version}_{os}_{arch}.tar.gz", "checksums.txt"
	targets := `["darwin/amd64","darwin/arm64","linux/amd64","linux/arm64"]`
	switch {
	case exists("Cargo.toml"):
		archive = name + "-v{version}-{triple}.tar.gz"
		sums = "SHA256SUMS"
	case exists("Package.swift") || strings.Contains(string(workflow), ".dmg"):
		archive = strings.ToUpper(name[:1]) + name[1:] + "-v{version}-aarch64.dmg"
		targets = `["darwin/arm64"]`
	case exists("go.mod"):
	default:
		return fmt.Errorf("unsupported repository layout")
	}
	text := fmt.Sprintf("repository = %q\n[artifacts]\narchive = %q\nchecksums = %q\ntargets = %s\n", *repo, archive, sums, targets)
	if strings.Contains(string(workflow), "update-"+name+".yml") && strings.Contains(string(workflow), "ch55secake/homebrew-tap") && !strings.HasSuffix(archive, ".dmg") {
		text += fmt.Sprintf("[homebrew]\ntap = \"ch55secake/homebrew-tap\"\nformula = \"Formula/%s/%s.rb\"\nbranch = \"automation/%s-formula\"\n", name[:1], name, name)
		if exists("contrib/providers/boat.py") {
			text += "[[homebrew.resources]]\nname = \"boat\"\npath = \"contrib/providers/boat.py\"\n"
		}
	}
	if _, e := observe.Load(strings.NewReader(text)); e != nil {
		return e
	}
	if *dry {
		_, e := io.WriteString(out, text)
		return e
	}
	f, e := os.OpenFile("conflux.toml", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if e != nil {
		return e
	}
	if _, e = f.WriteString(text); e != nil {
		_ = f.Close()
		return e
	}
	if e := f.Close(); e != nil {
		return e
	}
	log := output(out)
	log.heading("init", *repo)
	log.row("✓", "Created", "conflux.toml")
	log.row("→", "Next", "Review the archive names and targets, then run conflux plan")
	return log.err
}
