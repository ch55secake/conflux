package main

import (
	"context"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/ch55secake/conflux/internal/brew"
	"github.com/ch55secake/conflux/internal/observe"
)

func tapWriter(ctx context.Context, c observe.Config, s observe.Snapshot, dir string) (brew.Store, brew.Validate, error) {
	h := c.Homebrew
	owner, repo, _ := strings.Cut(h.Tap, "/")
	tap := owner + "/" + strings.TrimPrefix(repo, "homebrew-")
	run := func(ctx context.Context, args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, args[0], args[1:]...)
		cmd.Dir = dir
		if args[0] != "gh" && args[0] != "git" {
			cmd.Env = []string{"HOMEBREW_NO_AUTO_UPDATE=1"}
			for _, key := range []string{"HOME", "PATH", "TMPDIR", "LANG", "USER", "SHELL"} {
				if v, ok := os.LookupEnv(key); ok {
					cmd.Env = append(cmd.Env, key+"="+v)
				}
			}
		}
		b, e := cmd.Output()
		return strings.TrimSpace(string(b)), e
	}
	actual, e := run(ctx, "brew", "--repository", tap)
	if e != nil {
		return nil, nil, e
	}
	abs, e := filepath.Abs(dir)
	if e != nil || abs != actual {
		return nil, nil, fmt.Errorf("use the isolated worker's %s checkout", tap)
	}
	remote, e := run(ctx, "git", "remote", "get-url", "origin")
	if e != nil || strings.TrimSuffix(remote, ".git") != "https://github.com/"+h.Tap && strings.TrimSuffix(remote, ".git") != "git@github.com:"+h.Tap {
		return nil, nil, fmt.Errorf("unexpected tap remote")
	}
	checkout := brew.Checkout{Dir: dir, Remote: remote}
	marker := func(sha string) string { return "<!-- conflux " + c.Repository + " " + sha + " -->" }
	checkout.Read = func(ctx context.Context, branch string) (brew.Head, error) {
		now := observe.GitHub(ctx).Observe(c, s.Tag)
		if now.Stale || now.Problem != "" || now.Commit != s.Commit || now.Latest != s.Tag || !maps.Equal(now.AssetIDs, s.AssetIDs) || !maps.Equal(now.Assets, s.Assets) || !maps.Equal(now.Resources, s.Resources) {
			return brew.Head{}, fmt.Errorf("release evidence changed")
		}
		head := brew.Head{Base: now.TapCommit, Commit: now.ProposalCommit, Latest: strings.TrimPrefix(now.Latest, "v"), Number: now.PR}
		if now.PR != 0 {
			if now.PRBranch != branch || !strings.Contains(now.PRBody, marker(now.ProposalCommit)) {
				return head, fmt.Errorf("unmanaged branch or changed PR head")
			}
			head.Version = strings.TrimPrefix(now.Proposal.Tag, "v")
			head.Owner = c.Repository
		}
		return head, nil
	}
	checkout.Submit = func(ctx context.Context, p brew.Proposal, sha string) (int, error) {
		path := "repos/" + h.Tap + "/pulls"
		method := "POST"
		if p.Expected.Number != 0 {
			path += "/" + strconv.Itoa(p.Expected.Number)
			method = "PATCH"
		}
		args := []string{"gh", "api", "--hostname", "github.com", "--method", method, path, "--jq", ".number", "-f", "title=chore: distribute " + c.Repository + " v" + p.Target, "-f", "body=" + marker(sha) + "\n\nhttps://github.com/" + c.Repository + "/releases/tag/v" + p.Target}
		if method == "POST" {
			args = append(args, "-f", "head="+p.Branch, "-f", "base=main")
		}
		b, e := run(ctx, args...)
		if e != nil {
			return 0, e
		}
		return strconv.Atoi(b)
	}
	var packages []brew.Package
	for _, path := range []string{h.Formula, h.Cask} {
		if path == "" {
			continue
		}
		name := strings.TrimSuffix(filepath.Base(path), ".rb")
		if !regexp.MustCompile(`^[a-z0-9][a-z0-9+._-]*$`).MatchString(name) {
			return nil, nil, fmt.Errorf("invalid Homebrew package name")
		}
		pkg := brew.Package{Name: tap + "/" + name, Path: path, Expected: name + " " + s.Tag[1:]}
		if path == h.Formula {
			binary := strings.TrimSuffix(name, "-cli")
			pkg.VersionCommand = []string{binary, "--version"}
			pkg.Expected = binary + " " + s.Tag[1:]
		}
		packages = append(packages, pkg)
	}
	return checkout, checkout.Validate(run, packages), nil
}
