package release

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"

	"github.com/Masterminds/semver/v3"
)

// Reconcile reads a full checkout of the default branch, not necessarily the
// commit that triggered the run. The durable queue is the first-parent history
// after the last public release. A tag alone is not proof of publication.
func (g GitHub) Reconcile(ctx context.Context, dir, repo, branch string, cargo, write bool) (Proposal, error) {
	if g.Token == "" || branch == "" || !regexp.MustCompile(`^[\w.-]+/[\w.-]+$`).MatchString(repo) {
		return Proposal{}, fmt.Errorf("GitHub reconciliation requires GH_TOKEN, owner/repository and default branch")
	}
	root := "https://api.github.com/repos/" + repo
	base, err := g.publishedBase(ctx, root)
	if err != nil {
		return Proposal{}, err
	}
	latest, err := Baseline(ctx, dir, "", "")
	if err != nil {
		return Proposal{}, err
	}
	span := "HEAD"
	if base != "" {
		span = "refs/tags/" + base + "..HEAD"
		if err := exec.CommandContext(ctx, "git", "-C", dir, "merge-base", "--is-ancestor", "refs/tags/"+base, "HEAD").Run(); err != nil {
			return Proposal{}, fmt.Errorf("published tag %s is missing or unreachable from %s", base, branch)
		}
	}
	// A release PR always changes CHANGELOG.md. Use the merge's diff against
	// its first parent, not the release branch's unreviewed head commit.
	log, err := exec.CommandContext(ctx, "git", "-C", dir, "log", "--first-parent", "--diff-merges=first-parent", "--reverse", "--format=%H", span, "--", "CHANGELOG.md").Output()
	if err != nil {
		return Proposal{}, fmt.Errorf("find release merges: %w", err)
	}
	var pending string
	if latest != "" && "v"+latest != base {
		pending = "v" + latest
	}
	if merges := strings.Fields(string(log)); len(merges) > 0 {
		sha := merges[0]
		pr, err := g.releasePR(ctx, root, repo, branch, sha)
		if err != nil {
			return Proposal{}, err
		}
		if pr == 0 {
			return Proposal{}, fmt.Errorf("CHANGELOG.md changed at %s without a merged automation/conflux-release PR into %s", sha, branch)
		}
		return approvedPlan(ctx, dir, repo, cargo, base, pending, sha, pr)
	}
	if pending != "" {
		return Proposal{}, fmt.Errorf("unpublished tag %s has no matching approved release merge; refusing to advance", pending)
	}
	p, err := Propose(ctx, dir, repo, cargo, write)
	if err == nil && p.Action == "publish" {
		return Proposal{}, fmt.Errorf("no approved release merge for %s", p.Tag)
	}
	return p, err
}

func (g GitHub) publishedBase(ctx context.Context, root string) (string, error) {
	var best *semver.Version
	for page := 1; ; page++ {
		var list []remote
		if err := g.request(ctx, "GET", fmt.Sprintf("%s/releases?per_page=100&page=%d", root, page), nil, &list); err != nil {
			return "", err
		}
		for _, r := range list {
			if r.Draft || r.Prerelease || !strings.HasPrefix(r.Tag, "v") || Channel("stable", r.Tag[1:]) != nil {
				continue
			}
			v, _ := semver.StrictNewVersion(r.Tag[1:])
			if best == nil || v.GreaterThan(best) {
				best = v
			}
		}
		if len(list) < 100 {
			break
		}
	}
	if best == nil {
		return "", nil
	}
	return "v" + best.String(), nil
}

func (g GitHub) releasePR(ctx context.Context, root, repo, branch, sha string) (int, error) {
	for page := 1; ; page++ {
		var pulls []struct {
			Number int
			Merged string `json:"merged_at"`
			Merge  string `json:"merge_commit_sha"`
			Base   struct{ Ref string }
			Head   struct {
				Ref  string
				Repo struct {
					Name string `json:"full_name"`
				}
			}
		}
		url := fmt.Sprintf("%s/commits/%s/pulls?per_page=100&page=%d", root, sha, page)
		if err := g.request(ctx, "GET", url, nil, &pulls); err != nil {
			return 0, err
		}
		for _, pr := range pulls {
			if pr.Merged != "" && pr.Merge == sha && pr.Base.Ref == branch && pr.Head.Repo.Name == repo && pr.Head.Ref == "automation/conflux-release" {
				return pr.Number, nil
			}
		}
		if len(pulls) < 100 {
			return 0, nil
		}
	}
}

func approvedPlan(ctx context.Context, dir, repo string, cargo bool, base, pending, sha string, pr int) (Proposal, error) {
	if pending != "" {
		ref := "refs/tags/" + pending
		pinned, err := exec.CommandContext(ctx, "git", "-C", dir, "rev-parse", "--verify", ref+"^{commit}").Output()
		if err != nil || strings.TrimSpace(string(pinned)) != sha {
			return Proposal{}, fmt.Errorf("unpublished tag %s does not pin approved PR #%d at %s", pending, pr, sha)
		}
	}
	tmp, err := os.MkdirTemp("", "conflux-approved-*")
	if err != nil {
		return Proposal{}, err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	if err := exec.CommandContext(ctx, "git", "-C", dir, "worktree", "add", "--detach", "--quiet", tmp, sha).Run(); err != nil {
		return Proposal{}, fmt.Errorf("check out approved PR #%d at %s: %w", pr, sha, err)
	}
	defer func() { _ = exec.Command("git", "-C", dir, "worktree", "remove", "--force", tmp).Run() }()
	p, err := propose(ctx, tmp, repo, cargo, false, pending)
	if err != nil {
		return Proposal{}, fmt.Errorf("approved PR #%d at %s: %w", pr, sha, err)
	}
	if p.Action != "publish" || p.Base != base || pending != "" && p.Tag != pending {
		return Proposal{}, fmt.Errorf("PR #%d at %s does not match the approved release after %q (pending tag %q)", pr, sha, base, pending)
	}
	// An existing tag on an unrelated branch is invisible to --merged.
	if pending == "" {
		tags, err := exec.CommandContext(ctx, "git", "-C", dir, "tag", "--list", p.Tag).Output()
		if err != nil || len(tags) != 0 {
			return Proposal{}, fmt.Errorf("cannot establish that %s is free for approved PR #%d", p.Tag, pr)
		}
	}
	p.Commit, p.PR = sha, pr
	return p, nil
}
