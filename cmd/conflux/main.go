package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"github.com/ch55secake/conflux/internal/observe"
	"io"
	"os"
	"time"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr, observe.GitHub(ctx).Observe)
	os.Exit(code)
}
func run(ctx context.Context, args []string, out, errOut io.Writer, read func(observe.Config, string) observe.Snapshot) int {
	if len(args) == 0 || args[0] != "status" && args[0] != "plan" && args[0] != "verify" {
		_, _ = fmt.Fprintln(errOut, "usage: conflux status|plan|verify [--config conflux.toml] [--tag vX.Y.Z] [--json]")
		return 2
	}
	fs := flag.NewFlagSet(args[0], flag.ContinueOnError)
	fs.SetOutput(errOut)
	config := fs.String("config", "conflux.toml", "release contract")
	tag := fs.String("tag", "", "stable release tag")
	machine := fs.Bool("json", false, "output JSON")
	if fs.Parse(args[1:]) != nil || fs.NArg() != 0 {
		return 2
	}
	f, e := os.Open(*config)
	if e != nil {
		_, _ = fmt.Fprintln(errOut, e)
		return 2
	}
	defer func() { _ = f.Close() }()
	c, e := observe.Load(f)
	if e != nil {
		_, _ = fmt.Fprintln(errOut, e)
		return 2
	}
	s := read(c, *tag)
	r := c.Evaluate(s)
	if args[0] == "verify" {
		r = c.Verify(s, observe.Stream(ctx, c.Repository))
	}
	if *machine {
		e = json.NewEncoder(out).Encode(struct {
			Repository string
			Snapshot   observe.Snapshot
			Report     observe.Report
		}{c.Repository, s, r})
	} else {
		pr := "none"
		if s.PR != 0 {
			pr = fmt.Sprintf("#%d %s", s.PR, s.Proposal.Tag)
		} else if s.Problem != "" || s.Stale {
			pr = "unknown"
		}
		_, e = fmt.Fprintf(out, "%s %s %s\nGitHub: %s\nAssets: %d/%d (%s)\nHomebrew: %s %s\nPR: %s\n", c.Repository, s.Tag, s.Commit, r.Publication, len(s.Assets), len(c.Artifacts.Targets)+1, r.Integrity, s.Tap.Tag, r.Distribution, pr)
		if e == nil && args[0] == "plan" {
			_, e = fmt.Fprintln(out, "Action:", r.Action)
			if e == nil && r.Distribution == "pending_distribution" {
				_, e = fmt.Fprintln(out, c.Homebrew.Formula, "→", s.Tag, "on", c.Homebrew.Branch)
			}
		}
		if e == nil && r.Reason != "" {
			_, e = fmt.Fprintln(out, r.Reason)
		}
	}
	if e != nil || r.Action == "blocked" {
		return 1
	}
	return 0
}
