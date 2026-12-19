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
	if len(args) == 0 || fs.Parse(args[1:]) != nil {
		return 2
	}
	name := args[0]
	handler := func(ctx context.Context, m ledger.Manifest) error {
		src := release.Source{Dir: *dir, Tag: m.Tag, Commit: m.Commit}
		if e := src.Clean(ctx); e != nil {
			return e
		}
		if name == "prepare" {
			return src.Prepare(ctx)
		}
		if e := src.Check(ctx); e != nil {
			return e
		}
		b, e := exec.CommandContext(ctx, "git", "-C", *dir, "rev-parse", "HEAD").Output()
		if e != nil || strings.TrimSpace(string(b)) != m.Commit {
			return fmt.Errorf("checkout does not match release")
		}
		if name == "publish" {
			if !*github {
				return fmt.Errorf("publication requires --github")
			}
			g := release.GitHub{Client: http.DefaultClient, Token: os.Getenv("GH_TOKEN")}
			notes, e := src.Notes(ctx)
			if e != nil {
				return e
			}
			return g.Publish(ctx, m, *assets, notes)
		}
		if name == "verify" && fs.NArg() == 0 {
			return m.Check(*assets)
		}
		return release.Script(*dir, fs.Args())(ctx, m)
	}
	p := release.Pipeline{Path: *path, Assets: *assets, Steps: map[string]release.Step{name: handler}}
	if e := p.Run(ctx, name); e != nil {
		_, _ = fmt.Fprintln(stderr, e)
		return 1
	}
	return 0
}
