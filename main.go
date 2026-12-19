package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"github.com/ch55secake/conflux/internal/observe"
	"github.com/ch55secake/conflux/internal/tui"
	"github.com/charmbracelet/x/term"
	"io"
	"maps"
	"os"
	"slices"
	"time"
)

// Set at link time by the release build.
var version = "dev"

func main() {
	if interactive(os.Args[1:], term.IsTerminal(os.Stdin.Fd()), term.IsTerminal(os.Stdout.Fd()), os.Getenv("CI") != "" || os.Getenv("GITHUB_ACTIONS") != "") {
		if e := tui.Run(os.Getenv("CONFLUX_PROJECTS")); e != nil {
			_, _ = fmt.Fprintln(os.Stderr, e)
			os.Exit(1)
		}
		return
	}
	timeout := 2 * time.Minute
	if len(os.Args) > 1 && (os.Args[1] == "release" || os.Args[1] == "stage" || os.Args[1] == "package" || os.Args[1] == "recover") {
		timeout = 30 * time.Minute
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr, observe.GitHub(ctx).Observe)
	os.Exit(code)
}
func interactive(args []string, in, out, ci bool) bool { return len(args) == 0 && in && out && !ci }
func run(ctx context.Context, args []string, out, errOut io.Writer, read func(observe.Config, string) observe.Snapshot) int {
	if len(args) == 1 && (args[0] == "--version" || args[0] == "version") {
		if _, err := fmt.Fprintln(out, "conflux", version); err != nil {
			return 1
		}
		return 0
	}
	const usage = "usage: conflux init|status|plan|verify|release|recover|stage|package|history|coordinate|rollback [options]"
	if len(args) > 0 && (args[0] == "help" || args[0] == "--help") {
		_, _ = fmt.Fprintln(out, usage)
		return 0
	}
	if len(args) > 0 && args[0] == "rollback" {
		if e := rollback(args[1:], out); e != nil {
			_, _ = fmt.Fprintln(errOut, e)
			return 1
		}
		return 0
	}
	if len(args) > 0 && args[0] == "coordinate" {
		if e := coordinate(args[1:], out); e != nil {
			_, _ = fmt.Fprintln(errOut, e)
			return 1
		}
		return 0
	}
	if len(args) > 0 && args[0] == "package" {
		if e := packageCommand(ctx, args[1:]); e != nil {
			_, _ = fmt.Fprintln(errOut, e)
			return 1
		}
		return 0
	}
	if len(args) > 0 && args[0] == "history" {
		if e := history(args[1:], out); e != nil {
			_, _ = fmt.Fprintln(errOut, e)
			return 1
		}
		return 0
	}
	if len(args) > 0 && args[0] == "init" {
		if e := initialize(args[1:], out); e != nil {
			_, _ = fmt.Fprintln(errOut, e)
			return 1
		}
		return 0
	}
	if len(args) > 0 && (args[0] == "release" || args[0] == "recover" && !onlyHomebrew(args)) {
		if e := orchestrate(ctx, args, out, errOut); e != nil {
			_, _ = fmt.Fprintln(errOut, e)
			return 1
		}
		return 0
	}
	if len(args) > 0 && args[0] == "stage" {
		return stageCommand(ctx, args[1:], errOut)
	}
	if len(args) == 0 || args[0] != "status" && args[0] != "plan" && args[0] != "verify" && args[0] != "recover" {
		_, _ = fmt.Fprintln(errOut, usage)
		return 2
	}
	fs := flag.NewFlagSet(args[0], flag.ContinueOnError)
	fs.SetOutput(errOut)
	config := fs.String("config", "conflux.toml", "release contract")
	tag := fs.String("tag", "", "stable release tag")
	machine := fs.Bool("json", false, "output JSON")
	var only string
	var dry bool
	var apply bool
	var tapDir string
	if args[0] == "recover" {
		fs.StringVar(&only, "only", "", "distribution target")
		fs.BoolVar(&dry, "dry-run", false, "preview changes")
		fs.BoolVar(&apply, "apply", false, "submit a verified tap proposal")
		fs.StringVar(&tapDir, "tap-checkout", "", "isolated Homebrew tap checkout")
	}
	if fs.Parse(args[1:]) != nil || fs.NArg() != 0 {
		return 2
	}
	if args[0] == "recover" && (dry == apply || apply && tapDir == "" || only != "homebrew" || *tag == "") {
		_, _ = fmt.Fprintln(errOut, "recover requires --tag vX.Y.Z --only homebrew and either --dry-run or --apply --tap-checkout DIR")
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
	var changes map[string]string
	if apply && (r.Action == "open_pr" || r.Action == "update_pr") {
		store, gate, err := tapWriter(ctx, c, s, tapDir)
		if err != nil {
			_, _ = fmt.Fprintln(errOut, err)
			return 1
		}
		r, changes = c.RecoverHomebrew(ctx, s, observe.Stream(ctx, c.Repository), store, gate)
	} else if dry || apply {
		r, changes = c.RecoverHomebrew(ctx, s, observe.Stream(ctx, c.Repository), nil, nil)
	}
	if args[0] == "verify" {
		r = c.Verify(s, observe.Stream(ctx, c.Repository))
	}
	if *machine {
		e = json.NewEncoder(out).Encode(struct {
			Repository string
			Snapshot   observe.Snapshot
			Report     observe.Report
			Preview    map[string]string `json:",omitempty"`
		}{c.Repository, s, r, changes})
	} else {
		pr := "none"
		if s.PR != 0 {
			pr = fmt.Sprintf("#%d %s", s.PR, s.Proposal.Tag)
		} else if s.Problem != "" || s.Stale {
			pr = "unknown"
		}
		expected := len(c.Names(s.Tag))
		if s.Layout != nil {
			expected = len(s.Layout)
		}
		_, e = fmt.Fprintf(out, "%s %s %s\nGitHub: %s\nAssets: %d/%d (%s)\nHomebrew: %s %s\nPR: %s\n", c.Repository, s.Tag, s.Commit, r.Publication, len(s.Assets), expected+1, r.Integrity, s.Tap.Tag, r.Distribution, pr)
		if e == nil && (args[0] == "plan" || dry) {
			_, e = fmt.Fprintln(out, "Action:", r.Action)
			if e == nil && (r.Action == "open_pr" || r.Action == "update_pr") {
				for _, path := range []string{c.Homebrew.Formula, c.Homebrew.Cask} {
					if path != "" && e == nil {
						_, e = fmt.Fprintln(out, path, "→", s.Tag, "on", c.Homebrew.Branch)
					}
				}
			}
		}
		if e == nil && dry {
			if len(changes) == 0 {
				_, e = fmt.Fprintln(out, "Dry run: no changes")
			}
			for _, path := range slices.Sorted(maps.Keys(changes)) {
				if e == nil {
					_, e = fmt.Fprintln(out, "Dry run:", path, "\n"+changes[path])
				}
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
