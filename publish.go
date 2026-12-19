package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/ch55secake/conflux/internal/ledger"
	"github.com/ch55secake/conflux/internal/observe"
	"github.com/ch55secake/conflux/internal/release"
)

// publish accepts a completed native build. It never executes the producer's
// scripts or moves a tag. Without --apply it only prepares the local inventory.
func publish(ctx context.Context, args []string, stderr io.Writer) error {
	start := time.Now()
	fs := flag.NewFlagSet("publish", flag.ContinueOnError)
	fs.SetOutput(stderr)
	config := fs.String("config", "conflux.toml", "release contract")
	dir := fs.String("assets", "dist", "directory of finished assets")
	tag := fs.String("tag", "", "version tag")
	repo := fs.String("repo", "", "expected owner/repository")
	commit := fs.String("commit", "", "expected full commit SHA")
	source := fs.Bool("source-only", false, "publish a release with no uploaded assets")
	notes := fs.String("notes", "", "Markdown file to prepend to generated release notes")
	changelog := fs.Bool("changelog", false, "use the approved Conflux changelog entry as release notes")
	title := fs.String("title", "", "release title")
	apply := fs.Bool("apply", false, "publish to an existing tag using GH_TOKEN")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 || !regexp.MustCompile(`^[\w.-]+/[\w.-]+$`).MatchString(*repo) ||
		!regexp.MustCompile(`^[a-f0-9]{40}$`).MatchString(*commit) || !strings.HasPrefix(*tag, "v") {
		return fmt.Errorf("publish requires --repo owner/name, --commit SHA and --tag vX.Y.Z")
	}
	m := ledger.Manifest{Schema: ledger.Schema, Repository: *repo, Commit: *commit, Tag: *tag, Channel: "stable", Builder: "native"}
	if strings.Contains(*tag, "-") {
		m.Channel = "prerelease"
	}
	if err := release.Channel(m.Channel, (*tag)[1:]); err != nil {
		return err
	}
	var body []byte
	if *changelog {
		content, err := os.ReadFile("CHANGELOG.md")
		if err != nil {
			return err
		}
		section, _, _ := strings.Cut(strings.TrimSpace(strings.TrimPrefix(string(content), "# Changelog")), "\n## ")
		if *notes != "" || !strings.HasPrefix(section, "## ["+(*tag)[1:]+"](") {
			return fmt.Errorf("expected the approved changelog entry for %s", *tag)
		}
		body = []byte(strings.TrimSpace(section))
	}
	if *notes != "" {
		var err error
		body, err = os.ReadFile(*notes)
		if err != nil {
			return err
		}
	}
	log := output(stderr)
	log.heading("publish", *repo+" "+*tag)
	if !*source {
		f, err := os.Open(*config)
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		cfg, err := observe.Load(f)
		if err != nil {
			return err
		}
		if cfg.Repository != *repo {
			return fmt.Errorf("repository does not match %s", *config)
		}
		m.Assets, err = release.Handoff(cfg, *tag, *dir)
		if err != nil {
			return err
		}
		if err := m.Check(*dir); err != nil {
			return err
		}
		log.row("✓", "Inventory", fmt.Sprintf("%d files checked", len(m.Assets)))
	}
	if !*apply {
		log.result("✓", good, "Ready to publish · no remote changes", start)
		return log.err
	}
	g := release.GitHub{Client: http.DefaultClient, Token: os.Getenv("GH_TOKEN"), Progress: log.item, Title: *title, GenerateNotes: !*changelog}
	var err error
	if *source {
		err = g.PublishSource(ctx, m, string(body))
	} else {
		err = g.Publish(ctx, m, *dir, string(body))
	}
	if err != nil {
		return err
	}
	log.result("✓", good, "Published https://github.com/"+*repo+"/releases/tag/"+*tag, start)
	return nil
}
