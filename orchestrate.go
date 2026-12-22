package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"github.com/ch55secake/conflux/internal/ledger"
	"github.com/ch55secake/conflux/internal/release"
	"io"
	"maps"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"
)

func onlyHomebrew(args []string) bool {
	return slices.Contains(args, "--only") || slices.Contains(args, "--only=homebrew")
}
func orchestrate(ctx context.Context, args []string, out, errOut io.Writer) error {
	start := time.Now()
	fs := flag.NewFlagSet(args[0], flag.ContinueOnError)
	config := fs.String("config", "conflux.toml", "release configuration")
	path := fs.String("manifest", "release.json", "one manifest per release")
	assets := fs.String("assets", "dist", "asset directory")
	channel := fs.String("channel", "", "stable, beta, canary, development or nightly")
	recovery := args[0] == "recover"
	var latest, explicit, from, tag string
	var reuse bool
	if recovery {
		fs.StringVar(&tag, "tag", "", "existing recovery tag")
	} else {
		fs.StringVar(&latest, "latest", "", "last stable version without v")
		fs.StringVar(&explicit, "version", "", "explicit higher version")
		fs.StringVar(&from, "promote", "", "verified source manifest")
		fs.BoolVar(&reuse, "compatible", false, "reuse version-independent artifacts on promotion")
	}
	apply := fs.Bool("apply", false, "run local stages")
	github := fs.Bool("github", false, "include GitHub publication")
	if e := parseFlags(fs, args[1:], out); e != nil {
		return e
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("%w: unexpected arguments; run conflux %s --help", errUsage, args[0])
	}
	if recovery && tag == "" {
		return fmt.Errorf("%w: recover requires --tag vX.Y.Z", errUsage)
	}
	c, e := loadConfig(*config)
	if e != nil {
		return e
	}
	m, e := ledger.Read(*path)
	create := errors.Is(e, os.ErrNotExist) && !recovery
	if create {
		omit := ""
		if explicit != "" {
			if sha, err := exec.CommandContext(ctx, "git", "rev-parse", "HEAD").Output(); err == nil {
				src := release.Source{Dir: ".", Tag: "v" + explicit, Commit: strings.TrimSpace(string(sha))}
				if src.Check(ctx) == nil {
					omit = src.Tag
				}
			}
		}
		base, e := release.Baseline(ctx, ".", latest, omit)
		if e != nil {
			return e
		}
		var workspace string
		var cargo, lock []byte
		if len(c.Cargo.Members) > 0 {
			cargo, e = os.ReadFile("Cargo.toml")
			if e != nil {
				return e
			}
			lock, e = os.ReadFile("Cargo.lock")
			if e != nil {
				return e
			}
			workspace, e = release.Workspace(cargo, lock, c.Cargo.Members)
			if e != nil {
				return e
			}
		}
		v, e := release.Next(base, explicit, workspace)
		if e != nil {
			return e
		}
		if workspace != "" && workspace != v {
			a, b, e := release.Cargo(string(cargo), string(lock), v, c.Cargo.Members)
			if e != nil {
				return e
			}
			if *apply {
				return fmt.Errorf("commit workspace and lockfile version %s before preparing the tag", v)
			}
			_, e = fmt.Fprintf(out, "# Cargo.toml\n%s\n# Cargo.lock\n%s\n", a, b)
			return e
		}
		b, e := exec.CommandContext(ctx, "git", "rev-parse", "HEAD").Output()
		if e != nil {
			return e
		}
		m = ledger.Manifest{Schema: ledger.Schema, Repository: c.Repository, Tag: "v" + v, Commit: strings.TrimSpace(string(b)), Channel: "stable", Builder: "local"}
		m.Expected = append(slices.Sorted(maps.Keys(c.Names(m.Tag))), c.Artifacts.Checksums)
		if *channel != "" {
			m.Channel = *channel
		}
		if from != "" {
			promoteStart := time.Now()
			var finish func(string, time.Time, error)
			if *apply {
				finish = beginStageTelemetry("promote", promoteStart)
			}
			err := func() error {
				src, e := ledger.Read(from)
				if e != nil {
					return e
				}
				if src.Commit != m.Commit || src.Repository != c.Repository {
					return fmt.Errorf("promotion source mismatch")
				}
				next, e := release.Promote(src, *assets, m.Channel, m.Tag, m.Expected, reuse)
				if e != nil {
					return e
				}
				m = next
				return nil
			}()
			if finish != nil {
				finish(m.Commit, time.Now(), err)
			}
			if err != nil {
				return err
			}
		}
		if c.Release.Executor != "" {
			m.Builder = c.Release.Executor
		}
	} else if e != nil {
		return e
	}
	if *channel != "" && m.Channel != *channel || !strings.HasPrefix(m.Tag, "v") || release.Channel(m.Channel, m.Tag[1:]) != nil {
		return fmt.Errorf("tag and channel disagree")
	}
	if m.Repository != c.Repository || recovery && m.Tag != tag || explicit != "" && "v"+explicit != m.Tag {
		return fmt.Errorf("manifest identity mismatch")
	}
	if recovery {
		if e := (release.Source{Dir: ".", Commit: m.Commit, Tag: m.Tag}).Check(ctx); e != nil {
			return e
		}
	}
	log := output(errOut)
	if terminal(out) {
		log = output(out)
		log.heading(args[0], m.Repository+"  "+m.Tag)
		log.item("commit", m.Commit)
		log.item("channel", m.Channel+" · "+m.Builder)
		if !*apply {
			log.item("manifest", *path)
			log.result("→", info, "Preview only. Add --apply to run the stages", start)
		}
		if log.err != nil {
			return log.err
		}
	} else {
		// scripts/release-source.sh reads these three fields from stdout.
		if _, e = fmt.Fprintf(out, "%s %s %s\n", m.Repository, m.Tag, m.Commit); e != nil {
			return e
		}
	}
	if !*apply {
		return nil
	}
	if c.Artifacts.GitHubDigests || c.Artifacts.Signature != "" {
		return fmt.Errorf("use conflux publish for native or signed handoffs")
	}
	if len(c.Release.Build) == 0 || len(c.Release.Package) == 0 || len(c.Release.Verify) == 0 {
		return fmt.Errorf("set release.build, package and verify argv")
	}
	if create {
		if e = os.Mkdir(*path+".lock", 0700); e != nil {
			return e
		}
		if _, e = os.Stat(*path); errors.Is(e, os.ErrNotExist) {
			e = m.Save(*path)
		} else {
			e = fmt.Errorf("manifest changed")
		}
		_ = os.Remove(*path + ".lock")
		if e != nil {
			return e
		}
	}
	steps := []string{"prepare", "build", "package", "verify"}
	if *github {
		steps = append(steps, "publish")
	}
	scripts := map[string][]string{"build": c.Release.Build, "package": c.Release.Package, "verify": c.Release.Verify}
	for _, name := range steps {
		if e := runStage(ctx, log, name, *path, *assets, ".", *github, scripts[name]); e != nil {
			return fmt.Errorf("%s: %w", m.Tag, e)
		}
	}
	message := m.Tag + " ready locally · " + *path
	if *github {
		message = m.Tag + " published on GitHub"
	}
	log.result("✓", good, message, start)
	return log.err
}
