package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/ch55secake/conflux/internal/ledger"
	"github.com/ch55secake/conflux/internal/release"
)

func stageCommand(ctx context.Context, args []string, stderr io.Writer) int {
	fs := flag.NewFlagSet("stage", flag.ContinueOnError)
	fs.SetOutput(stderr)
	path := fs.String("manifest", "release.json", "portable release manifest")
	assets := fs.String("assets", "dist", "asset directory")
	dir := fs.String("checkout", ".", "pinned source checkout")
	github := fs.Bool("github", false, "publish an existing remote tag via a verified draft")
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		log := output(stderr)
		log.line("  %s  conflux stage <prepare|build|package|verify|publish> [options] [-- command]", log.paint(bold, "Usage"))
		fs.PrintDefaults()
		if len(args) != 0 {
			return 0
		}
		return 2
	}
	if fs.Parse(args[1:]) != nil {
		return 2
	}
	log := output(stderr)
	if e := runStage(ctx, log, args[0], *path, *assets, *dir, *github, fs.Args()); e != nil {
		failure(stderr, e)
		return 1
	}
	return 0
}

func runStage(ctx context.Context, log *console, name, path, assets, dir string, github bool, argv []string) error {
	start := time.Now()
	ran := false
	handler := func(ctx context.Context, m ledger.Manifest) error {
		ran = true
		detail := map[string]string{
			"prepare": "Pinning the local tag",
			"build":   "Building artifacts · " + m.Builder,
			"package": "Assembling release files",
			"verify":  fmt.Sprintf("Checking %d files", len(m.Assets)),
			"publish": "Publishing to GitHub",
		}
		log.row("•", name, label(detail[name])+"  "+log.paint(dim, label(m.Tag)))
		src := release.Source{Dir: dir, Tag: m.Tag, Commit: m.Commit}
		if e := src.Clean(ctx); e != nil {
			return e
		}
		if name == "prepare" {
			return src.Prepare(ctx)
		}
		if e := src.Check(ctx); e != nil {
			return e
		}
		b, e := exec.CommandContext(ctx, "git", "-C", dir, "rev-parse", "HEAD").Output()
		if e != nil || strings.TrimSpace(string(b)) != m.Commit {
			return fmt.Errorf("checkout does not match release")
		}
		if name == "publish" {
			if !github {
				return fmt.Errorf("publication requires --github")
			}
			g := release.GitHub{Client: http.DefaultClient, Token: os.Getenv("GH_TOKEN"), Progress: log.item}
			notes, e := src.Notes(ctx)
			if e != nil {
				return e
			}
			if e := g.Publish(ctx, m, assets, notes); e != nil {
				return e
			}
			log.item("release", "https://github.com/"+m.Repository+"/releases/tag/"+m.Tag)
			return nil
		}
		if name == "verify" && len(argv) == 0 {
			return m.Check(assets)
		}
		return release.Script(dir, argv)(ctx, m)
	}
	p := release.Pipeline{Path: path, Assets: assets, Steps: map[string]release.Step{name: handler}}
	if e := p.Run(ctx, name); e != nil {
		return fmt.Errorf("%s failed after %s: %w", name, elapsed(time.Since(start)), e)
	}
	if ran {
		log.line("    %s %s", log.paint(good, "✓ done in"), log.paint(dim, elapsed(time.Since(start))))
	} else {
		log.row("↷", name, log.paint(dim, "already complete"))
	}
	return nil
}
