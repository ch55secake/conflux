package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/ch55secake/conflux/internal/observe"
	"github.com/ch55secake/conflux/internal/release"
	"github.com/ch55secake/conflux/internal/telemetry"
)

// Set at link time by the release build.
var version = "dev"

func main() {
	if len(os.Args) == 2 && os.Args[1] == telemetry.WorkerCommand {
		telemetry.Deliver(os.Stdin)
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

type reader func(observe.Config, string) observe.Snapshot

func run(ctx context.Context, args []string, out, errOut io.Writer, read reader) int {
	if len(args) == 0 {
		args = []string{"releases"}
	} else if args[0] == "--json" || args[0] == "--owner" || strings.HasPrefix(args[0], "--owner=") {
		args = append([]string{"releases"}, args...)
	}
	if args[0] == "help" && len(args) == 2 {
		args = []string{args[1], "--help"}
	}
	var err error
	switch args[0] {
	case "version", "--version", "-v":
		_, err = fmt.Fprintln(out, "conflux", version)
	case "help", "--help", "-h":
		err = help(out)
	case "releases", "deployments":
		err = releases(ctx, args[0], args[1:], out)
	case "propose":
		err = propose(ctx, args[1:], out)
	case "publish":
		err = publish(ctx, args[1:], out)
	case "rollback":
		err = rollback(args[1:], out)
	case "coordinate":
		err = coordinate(args[1:], out)
	case "package":
		err = packageCommand(ctx, args[1:], out, errOut)
	case "history":
		err = history(args[1:], out)
	case "init":
		err = initialize(args[1:], out)
	case "stage":
		err = stageCommand(ctx, args[1:], out)
	case "release", "recover":
		if args[0] == "recover" && onlyHomebrew(args) {
			return inspect(ctx, args, out, errOut, read)
		}
		err = orchestrate(ctx, args, out, errOut)
	case "status", "plan", "verify":
		return inspect(ctx, args, out, errOut, read)
	default:
		failure(errOut, fmt.Errorf("unknown command %q; run conflux help", args[0]))
		return 2
	}
	return exitCode(err, errOut)
}

func exitCode(err error, stderr io.Writer) int {
	if err == nil || errors.Is(err, flag.ErrHelp) {
		return 0
	}
	failure(stderr, err)
	if errors.Is(err, errUsage) {
		return 2
	}
	return 1
}

func propose(ctx context.Context, args []string, out io.Writer) error {
	fs := flag.NewFlagSet("propose", flag.ContinueOnError)
	repo := fs.String("repo", os.Getenv("GITHUB_REPOSITORY"), "owner/repository")
	cargo := fs.Bool("cargo", false, "update the root Cargo package and lockfile")
	write := fs.Bool("write", false, "write proposed files locally")
	branch := fs.String("github-branch", "", "reconcile approved merges from a full default-branch checkout using GH_TOKEN")
	machine := fs.Bool("json", false, "output JSON")
	if err := parseFlags(fs, args, out); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("%w: unexpected arguments", errUsage)
	}
	var p release.Proposal
	var err error
	if *branch != "" {
		g := release.GitHub{Client: http.DefaultClient, Token: os.Getenv("GH_TOKEN")}
		p, err = g.Reconcile(ctx, ".", *repo, *branch, *cargo, *write)
	} else {
		p, err = release.Propose(ctx, ".", *repo, *cargo, *write)
	}
	if err != nil {
		return err
	}
	// The proposal workflow reads JSON from a pipe.
	if *machine || !terminal(out) {
		return json.NewEncoder(out).Encode(p)
	}
	log := output(out)
	log.heading("propose", *repo)
	if p.Base != "" {
		log.row("·", "Baseline", p.Base)
	}
	switch p.Action {
	case "none":
		log.row("✓", "Changes", "No releasable changes")
	case "publish":
		log.row("✓", "Ready", p.Tag+" matches the committed changelog")
		if p.Commit != "" {
			log.item("approved", fmt.Sprintf("PR #%d · %s", p.PR, p.Commit))
		}
	case "propose":
		log.row("→", "Next", p.Tag)
		action := "would edit"
		if *write {
			action = "updated"
		}
		for _, file := range p.Files {
			log.item(action, file)
		}
	}
	if p.Notes != "" {
		log.line("")
		for line := range strings.SplitSeq(p.Notes, "\n") {
			log.line("  %s", label(line))
		}
	}
	return log.err
}

func inspect(ctx context.Context, args []string, out, errOut io.Writer, read reader) int {
	fs := flag.NewFlagSet(args[0], flag.ContinueOnError)
	config := fs.String("config", "conflux.toml", "release contract")
	tag := fs.String("tag", "", "stable release tag")
	machine := fs.Bool("json", false, "output JSON")
	var only string
	var dry bool
	var apply bool
	var tapDir string
	var all bool
	if args[0] == "status" {
		fs.BoolVar(&all, "all", false, "list projects from CONFLUX_PROJECTS")
	}
	if args[0] == "recover" {
		fs.StringVar(&only, "only", "", "distribution target")
		fs.BoolVar(&dry, "dry-run", false, "preview changes")
		fs.BoolVar(&apply, "apply", false, "submit a verified tap proposal")
		fs.StringVar(&tapDir, "tap-checkout", "", "isolated Homebrew tap checkout")
	}
	if err := parseFlags(fs, args[1:], out); err != nil {
		return exitCode(err, errOut)
	}
	if args[0] == "status" && (all || fs.NArg() != 0) {
		return projectStatus(fs, all, *tag, *machine, out, errOut, read)
	}
	if fs.NArg() != 0 {
		failure(errOut, fmt.Errorf("unexpected arguments; run conflux %s --help", args[0]))
		return 2
	}
	if args[0] == "recover" && (dry == apply || apply && tapDir == "" || only != "homebrew" || *tag == "") {
		failure(errOut, fmt.Errorf("recover requires --tag vX.Y.Z --only homebrew and either --dry-run or --apply --tap-checkout DIR"))
		return 2
	}
	if args[0] == "status" && *tag == "" && !fsHas(fs, "config") {
		if _, err := os.Stat(*config); errors.Is(err, os.ErrNotExist) {
			return exitCode(releaseOverview(ctx, "", *machine, out), errOut)
		}
	}
	c, e := loadConfig(*config)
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
			return exitCode(err, errOut)
		}
		r, changes = c.RecoverHomebrew(ctx, s, get, store, gate, verified)
	} else if dry || apply {
		r, changes = c.RecoverHomebrew(ctx, s, get, nil, nil, verified)
	}
	if args[0] == "verify" {
		r = c.Verify(s, get, verified)
	}
	if *machine {
		e = json.NewEncoder(out).Encode(inspection{c.Repository, s, r, changes})
	} else {
		log.report(c, s, r, dry, changes, start)
		e = log.err
	}
	if e != nil || r.Action == "blocked" {
		return 1
	}
	return 0
}
