package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/ch55secake/conflux/internal/overview"
	"github.com/charmbracelet/x/term"
)

func releases(ctx context.Context, command string, args []string, out io.Writer) error {
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	owner := fs.String("owner", "", "limit discovery to one GitHub user or organization")
	machine := fs.Bool("json", false, "include full timestamps, commits and GitHub links as JSON")
	if err := parseFlags(fs, args, out); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("%w: run conflux %s --help", errUsage, command)
	}
	return showOverview(ctx, *owner, *machine, out, command == "deployments")
}

func releaseOverview(ctx context.Context, owner string, machine bool, out io.Writer) error {
	return showOverview(ctx, owner, machine, out, false)
}

func showOverview(ctx context.Context, owner string, machine bool, out io.Writer, deploymentsOnly bool) error {
	log := output(out)
	if !machine && !deploymentsOnly {
		log.heading("releases", "GitHub · newest first")
	}
	rows, err := overview.Discover(ctx, owner)
	if len(rows) == 0 && err != nil {
		return fmt.Errorf("could not discover releases; check gh auth status: %w", err)
	}
	var published, deployed []overview.Project
	for _, row := range rows {
		if row.Deployment != nil {
			deployed = append(deployed, row)
		} else {
			published = append(published, row)
		}
	}
	if deploymentsOnly {
		rows = deployed
	}
	if machine {
		if rows == nil {
			rows = []overview.Project{}
		}
		if e := json.NewEncoder(out).Encode(rows); e != nil {
			return e
		}
	} else if len(rows) == 0 {
		log.line("  No Conflux projects found. Run conflux init in a project or try --owner OWNER.")
	} else {
		compact := false
		if f, ok := out.(*os.File); ok {
			width, _, e := term.GetSize(f.Fd())
			compact = e == nil && width < 96
		}
		if !deploymentsOnly && len(published) > 0 {
			log.releaseTable(published, time.Now(), compact)
		}
		if len(deployed) > 0 {
			log.deploymentTable(deployed, time.Now())
		}
	}
	if err != nil {
		return fmt.Errorf("incomplete release overview: %w", err)
	}
	return log.err
}

func (c *console) deploymentTable(rows []overview.Project, now time.Time) {
	c.heading("deployments", "GitHub · last successful apply")
	for _, p := range rows {
		d := p.Deployment
		c.line("  %s  %s", c.paint(bold, label(p.Repository)), label(d.Environment))
		if d.Applied == nil {
			c.line("    No verified apply in recent runs")
		} else {
			_, duration := c.runSummary(d.Applied, now)
			c.line("    %s  %s ago · %s  %s", c.paint(good, d.Revision[:8]), since(now.Sub(d.Applied.UpdatedAt)), duration, label(d.Applied.URL))
			if d.Version == "bootstrap" {
				c.line("    bootstrap  %s", d.Digest)
			} else {
				c.line("    %s  %s  %s", label(d.Application), c.paint(info, d.Version), d.Digest)
			}
		}
		if d.Published != "" && d.Published != d.Version {
			c.line("    %s published: %s", label(d.Application), label(d.Published))
		}
		if d.Attempt != nil && d.Attempt != d.Applied {
			state, _ := c.runSummary(d.Attempt, now)
			c.line("    Latest apply: %s  %s", state, label(d.Attempt.URL))
		}
		if d.Drift != nil {
			state, _ := c.runSummary(d.Drift, now)
			c.line("    Drift check: %s  %s ago  %s", state, since(now.Sub(d.Drift.CreatedAt)), label(d.Drift.URL))
		}
	}
}

func (c *console) releaseTable(rows []overview.Project, now time.Time, compact bool) {
	header := []string{"REPOSITORY", "TAG", "PUBLISHED (UTC)", "AGE", "DURATION", "RELEASE RUN"}
	table := [][]string{header}
	published := 0
	for _, p := range rows {
		tag, date, age, duration := "—", "—", "—", "—"
		state := c.paint(dim, "· No release")
		if p.Tag != "" {
			published++
			tag = c.paint(info, label(p.Tag))
			date = p.PublishedAt.UTC().Format("2006-01-02 15:04")
			age = since(now.Sub(p.PublishedAt))
			state = c.paint(dim, "· No workflow")
			if p.TagHasWorkflow {
				state = c.paint(dim, "· No match")
			}
		}
		if run := p.Workflow; run != nil {
			state, duration = c.runSummary(run, now)
		}
		table = append(table, []string{c.paint(bold, label(p.Repository)), tag, date, age, duration, state})
	}
	if compact {
		for i, row := range table {
			table[i] = append(row[:2], row[3:]...)
		}
	}
	if err := c.table(table); err != nil {
		return
	}
	c.line("\n  %s", c.paint(dim, fmt.Sprintf("%d projects · %d with a stable release", len(rows), published)))
	for _, p := range rows {
		if p.Activity == nil || p.Activity.State == "success" || p.Activity.State == "skipped" {
			continue
		}
		state, duration := c.runSummary(p.Activity, now)
		c.line("  %s  %s  %s  %s", state, label(p.Repository), duration, label(p.Activity.URL))
	}
}

func (c *console) runSummary(run *overview.Run, now time.Time) (string, string) {
	duration := (time.Duration(run.DurationSeconds) * time.Second).String()
	switch run.State {
	case "success":
		return c.paint(good, "✓ Success"), duration
	case "failure", "timed_out", "startup_failure":
		return c.paint(bad, "✗ Failed"), duration
	case "in_progress", "queued", "pending", "waiting", "requested":
		state := map[string]string{"in_progress": "Running", "queued": "Queued", "pending": "Pending", "waiting": "Waiting", "requested": "Requested"}
		return c.paint(warn, "→ "+state[run.State]), now.Sub(run.CreatedAt).Round(time.Second).String()
	default:
		return c.paint(warn, "! "+strings.ReplaceAll(label(run.State), "_", " ")), duration
	}
}

func since(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	}
}
