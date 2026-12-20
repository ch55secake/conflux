package main

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/ch55secake/conflux/internal/observe"
	"github.com/charmbracelet/x/ansi"
)

func (c *console) verification(s observe.Snapshot) func(string) {
	c.row("•", "Verifying", fmt.Sprintf("%d files against SHA-256 digests", len(s.Assets)))
	width := 0
	for name := range s.Assets {
		width = max(width, ansi.StringWidth(label(name)))
	}
	return func(name string) {
		file := label(name)
		padding := strings.Repeat(" ", width-ansi.StringWidth(file))
		c.line("    %s %s%s  %s", c.paint(good, "✓"), file, padding, c.paint(dim, s.Assets[name][:12]))
	}
}

func (c *console) source(s observe.Snapshot, requested string) {
	tag := s.Tag
	if tag == "" {
		tag = requested
	}
	if !s.Published {
		c.row("!", "GitHub", strings.TrimSpace(label(tag)+"  publication unknown"))
		return
	}
	detail := c.paint(info, label(tag)) + "  published"
	if s.Commit != "" {
		detail += c.paint(dim, "  ·  "+label(s.Commit[:min(8, len(s.Commit))]))
	}
	c.row("✓", "GitHub", detail)
}

func (c *console) report(cfg observe.Config, s observe.Snapshot, r observe.Report, dry bool, changes map[string]string, start time.Time) {
	files := cfg.Names(s.Tag)
	if s.Layout != nil {
		files = s.Layout
	}
	total := len(files)
	if !cfg.Artifacts.GitHubDigests {
		total++
	}
	if cfg.Artifacts.Signature != "" {
		total++
	}
	count := fmt.Sprintf("%d/%d", len(s.Assets), total)
	switch r.Integrity {
	case "verified":
		c.row("✓", "Assets", count+"  SHA-256 verified")
	case "consistent":
		if cfg.Artifacts.GitHubDigests {
			c.row("✓", "Assets", count+"  GitHub digests available")
		} else {
			c.row("✓", "Assets", count+"  checksums match GitHub")
		}
	case "failed":
		c.row("✗", "Assets", count+"  integrity check failed")
		for _, name := range []string{cfg.Artifacts.Checksums, cfg.Artifacts.Signature} {
			if _, ok := s.Assets[name]; name != "" && !ok {
				c.item("missing", name)
			}
		}
		for _, name := range slices.Sorted(maps.Keys(files)) {
			if _, ok := s.Assets[name]; !ok {
				c.item("missing", name)
			} else if digest, ok := s.Checksums[name]; ok && digest != s.Assets[name] {
				c.item("mismatch", name)
			}
		}
		for _, name := range slices.Sorted(maps.Keys(s.Assets)) {
			if _, ok := files[name]; !ok && name != cfg.Artifacts.Checksums && name != cfg.Artifacts.Signature {
				c.item("extra", name)
			}
		}
	default:
		c.row("!", "Assets", "verification incomplete")
	}
	if cfg.Homebrew.Tap != "" {
		switch r.Distribution {
		case "already_current":
			c.row("✓", "Homebrew", c.paint(good, label(s.Tap.Tag))+"  up to date")
		case "pending_distribution":
			c.row("!", "Homebrew", c.paint(warn, label(s.Tap.Tag))+"  update pending")
		case "superseded":
			c.row("·", "Homebrew", label(s.Tap.Tag)+"  newer release available")
		default:
			c.row("!", "Homebrew", "status unknown")
		}
		if s.PR != 0 {
			c.item(fmt.Sprintf("PR #%d", s.PR), fmt.Sprintf("%s · https://github.com/%s/pull/%d", s.Proposal.Tag, cfg.Homebrew.Tap, s.PR))
		}
	}
	if r.Action == "open_pr" || r.Action == "update_pr" {
		for _, path := range []string{cfg.Homebrew.Formula, cfg.Homebrew.Cask} {
			if path != "" {
				c.item("update", path+" → "+s.Tag+" on "+cfg.Homebrew.Branch)
			}
		}
	}
	if dry {
		c.row("•", "Dry run", "no changes written")
		for _, path := range slices.Sorted(maps.Keys(changes)) {
			c.item("preview", path)
			c.line("%s", strings.TrimSuffix(changes[path], "\n"))
		}
	}
	mark, style, text := nextStep(s, r)
	c.result(mark, style, text, start)
}

func nextStep(s observe.Snapshot, r observe.Report) (string, string, string) {
	switch r.Action {
	case "blocked":
		return "✗", bad, "Blocked: " + r.Reason
	case "wait":
		next := fmt.Sprintf("Wait for Homebrew PR #%d to merge", s.PR)
		if strings.HasPrefix(r.Reason, "batch due ") {
			next = "Wait for the next batch · " + strings.TrimPrefix(r.Reason, "batch due ")
		} else if r.Reason != "" {
			next = "Wait for " + r.Reason + " to merge"
		}
		return "→", warn, next
	case "open_pr":
		return "→", warn, "Open a Homebrew PR for " + s.Tag
	case "update_pr":
		return "→", warn, fmt.Sprintf("Update Homebrew PR #%d to %s", s.PR, s.Tag)
	default:
		text := "No action needed"
		if r.Distribution == "superseded" {
			text = s.Tag + " is superseded. No action needed"
		} else if r.Integrity == "verified" {
			text = "Release verified"
		}
		return "✓", good, text
	}
}
