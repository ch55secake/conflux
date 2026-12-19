package brew

import (
	"context"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// Checkout is a dedicated disposable tap clone in an isolated Homebrew worker.
// It never checks out a PR head. A temporary index builds the proposed tree.
type Checkout struct {
	Dir, Remote string
	Read        func(context.Context, string) (Head, error)
	Submit      func(context.Context, Proposal, string) (int, error)
}

func (c Checkout) git(ctx context.Context, index string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = c.Dir
	if index != "" {
		cmd.Env = append(os.Environ(), "GIT_INDEX_FILE="+index)
	}
	b, e := cmd.Output()
	if e != nil {
		return "", fmt.Errorf("git %s: %w", args[0], e)
	}
	return strings.TrimSpace(string(b)), nil
}
func (c Checkout) Inspect(ctx context.Context, branch string) (Head, error) {
	h, e := c.Read(ctx, branch)
	if e != nil {
		return h, e
	}
	remote, e := c.git(ctx, "", "remote", "get-url", "--push", "origin")
	if e != nil || remote != c.Remote {
		return h, fmt.Errorf("unexpected tap origin")
	}
	local, e := c.git(ctx, "", "rev-parse", "HEAD")
	if e != nil || local != h.Base {
		return h, fmt.Errorf("tap checkout is stale")
	}
	dirty, e := c.git(ctx, "", "status", "--porcelain")
	if e != nil || dirty != "" {
		return h, fmt.Errorf("expected clean tap checkout")
	}
	refs, e := c.git(ctx, "", "ls-remote", "origin", "refs/heads/main", "refs/heads/"+branch)
	if e != nil {
		return h, e
	}
	found := map[string]string{}
	for _, line := range strings.Split(refs, "\n") {
		sha, ref, _ := strings.Cut(line, "\t")
		found[ref] = sha
	}
	if found["refs/heads/main"] != h.Base || found["refs/heads/"+branch] != h.Commit {
		return h, fmt.Errorf("tap refs changed or unmanaged branch")
	}
	return h, nil
}

// Validate stages the rendered files only while the package tools inspect them.
func (c Checkout) Validate(run Runner, packages []Package) Validate {
	return func(ctx context.Context, files map[string]string) (err error) {
		root, e := os.OpenRoot(c.Dir)
		if e != nil {
			return e
		}
		defer func() { _ = root.Close() }()
		for n, v := range files {
			info, e := root.Lstat(n)
			if e != nil || !info.Mode().IsRegular() {
				return fmt.Errorf("unexpected tap file %s", n)
			}
			original, e := root.ReadFile(n)
			if e != nil {
				return e
			}
			defer func() {
				if e := root.WriteFile(n, original, info.Mode()); e != nil {
					err = e
				}
			}()
			if e = root.WriteFile(n, []byte(v), info.Mode()); e != nil {
				return e
			}
		}
		return Gate(ctx, run, packages...)
	}
}
func (c Checkout) CompareAndPropose(ctx context.Context, p Proposal) (int, error) {
	tmp, e := os.MkdirTemp("", "conflux-index-")
	if e != nil {
		return 0, e
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	idx := filepath.Join(tmp, "index")
	if _, e = c.git(ctx, idx, "read-tree", p.Expected.Base); e != nil {
		return 0, e
	}
	for _, name := range slices.Sorted(maps.Keys(p.Files)) {
		path := filepath.Join(tmp, "content")
		if e = os.WriteFile(path, []byte(p.Files[name]), 0600); e != nil {
			return 0, e
		}
		sha, e := c.git(ctx, idx, "hash-object", "-w", path)
		if e != nil {
			return 0, e
		}
		if _, e = c.git(ctx, idx, "update-index", "--cacheinfo", "100644", sha, name); e != nil {
			return 0, e
		}
	}
	tree, e := c.git(ctx, idx, "write-tree")
	if e != nil {
		return 0, e
	}
	sha, e := c.git(ctx, idx, "commit-tree", tree, "-p", p.Expected.Base, "-m", "chore: distribute "+p.Owner+" v"+p.Target)
	if e != nil {
		return 0, e
	}
	head, e := c.Inspect(ctx, p.Branch)
	if e != nil {
		return 0, e
	}
	if head != p.Expected {
		return 0, fmt.Errorf("head changed before push")
	}
	ref := "refs/heads/" + p.Branch
	if _, e = c.git(ctx, "", "push", "--force-with-lease="+ref+":"+head.Commit, "origin", sha+":"+ref); e != nil {
		return 0, e
	}
	number, e := c.Submit(ctx, p, sha)
	if e != nil {
		return 0, fmt.Errorf("branch pushed at %s; inspect PR before retry: %w", sha, e)
	}
	return number, nil
}
