package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"github.com/ch55secake/conflux/internal/observe"
	"github.com/ch55secake/conflux/internal/release"
	"github.com/ch55secake/conflux/internal/tui"
	"github.com/charmbracelet/x/term"
	"io"
	"os"
	"time"
)

// Set at link time by the release build.
var version = "dev"

func main() {
	if interactive(os.Args[1:], term.IsTerminal(os.Stdin.Fd()), term.IsTerminal(os.Stdout.Fd()), os.Getenv("CI") != "" || os.Getenv("GITHUB_ACTIONS") != "") {
		if e := tui.Run(os.Getenv("CONFLUX_PROJECTS")); e != nil {
			failure(os.Stderr, e)
			os.Exit(1)
		}
		return
	}
	timeout := 2 * time.Minute
	if len(os.Args) > 1 && (os.Args[1] == "release" || os.Args[1] == "stage" || os.Args[1] == "package" || os.Args[1] == "recover" || os.Args[1] == "publish") {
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
	if len(args) > 0 && (args[0] == "help" || args[0] == "--help" || args[0] == "-h") {
		if help(out) != nil {
			return 1
		}
		return 0
	}
	fail := func(e error) int {
		failure(errOut, e)
		return 1
	}
	if len(args) > 0 && args[0] == "propose" {
		fs := flag.NewFlagSet("propose", flag.ContinueOnError)
		fs.SetOutput(errOut)
		repo := fs.String("repo", os.Getenv("GITHUB_REPOSITORY"), "owner/repository")
		cargo := fs.Bool("cargo", false, "update the root Cargo package and lockfile")
		write := fs.Bool("write", false, "write proposed files locally")
		if err := fs.Parse(args[1:]); err != nil {
			return fail(err)
		}
		if fs.NArg() != 0 {
			return fail(fmt.Errorf("unexpected arguments"))
		}
		p, err := release.Propose(ctx, ".", *repo, *cargo, *write)
		if err != nil {
			return fail(err)
		}
		if err := json.NewEncoder(out).Encode(p); err != nil {
			return fail(err)
		}
		return 0
	}
	if len(args) > 0 && args[0] == "publish" {
		if e := publish(ctx, args[1:], errOut); e != nil {
			return fail(e)
		}
		return 0
	}
	if len(args) > 0 && args[0] == "rollback" {
		if e := rollback(args[1:], out); e != nil {
			return fail(e)
		}
		return 0
	}
	if len(args) > 0 && args[0] == "coordinate" {
		if e := coordinate(args[1:], out); e != nil {
			return fail(e)
		}
		return 0
	}
	if len(args) > 0 && args[0] == "package" {
		if e := packageCommand(ctx, args[1:], errOut); e != nil {
			return fail(e)
		}
		return 0
	}
	if len(args) > 0 && args[0] == "history" {
		if e := history(args[1:], out); e != nil {
			return fail(e)
		}
		return 0
	}
	if len(args) > 0 && args[0] == "init" {
		if e := initialize(args[1:], out); e != nil {
			return fail(e)
		}
		return 0
	}
	if len(args) > 0 && (args[0] == "release" || args[0] == "recover" && !onlyHomebrew(args)) {
		if e := orchestrate(ctx, args, out, errOut); e != nil {
			return fail(e)
		}
		return 0
	}
	if len(args) > 0 && args[0] == "stage" {
		return stageCommand(ctx, args[1:], errOut)
	}
	if len(args) == 0 || args[0] != "status" && args[0] != "plan" && args[0] != "verify" && args[0] != "recover" {
		if len(args) > 0 {
			failure(errOut, fmt.Errorf("unknown command %q", args[0]))
		}
		_ = help(errOut)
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
		failure(errOut, fmt.Errorf("recover requires --tag vX.Y.Z --only homebrew and either --dry-run or --apply --tap-checkout DIR"))
		return 2
	}
	f, e := os.Open(*config)
	if e != nil {
		failure(errOut, e)
		return 2
	}
	defer func() { _ = f.Close() }()
	c, e := observe.Load(f)
	if e != nil {
		failure(errOut, e)
		return 2
	}
	start := time.Now()
	log := output(out)
	if !*machine {
		log.heading(args[0], c.Repository)
	}
	s := read(c, *tag)
	r := c.Evaluate(s)
	var verified func(string)
	if !*machine {
		log.source(s, *tag)
		if r.Integrity == "consistent" && (args[0] == "verify" || args[0] == "recover") {
			verified = log.verification(s)
		}
	}
	get := observe.Stream(ctx, c.Repository)
	var changes map[string]string
	if apply && (r.Action == "open_pr" || r.Action == "update_pr") {
		store, gate, err := tapWriter(ctx, c, s, tapDir)
		if err != nil {
			return fail(err)
		}
		r, changes = c.RecoverHomebrew(ctx, s, get, store, gate, verified)
	} else if dry || apply {
		r, changes = c.RecoverHomebrew(ctx, s, get, nil, nil, verified)
	}
	if args[0] == "verify" {
		r = c.Verify(s, get, verified)
	}
	if *machine {
		e = json.NewEncoder(out).Encode(struct {
			Repository string
			Snapshot   observe.Snapshot
			Report     observe.Report
			Preview    map[string]string `json:",omitempty"`
		}{c.Repository, s, r, changes})
	} else {
		log.report(c, s, r, dry, changes, start)
		e = log.err
	}
	if e != nil || r.Action == "blocked" {
		return 1
	}
	return 0
}
