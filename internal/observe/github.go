package observe

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"time"
)

type Reader func(path, accept string) ([]byte, error)

func GitHub(ctx context.Context) Reader {
	return func(path, accept string) ([]byte, error) {
		cmd := exec.CommandContext(ctx, "gh", "api", "--hostname", "github.com", "--method", "GET", "repos/"+path, "-H", "Accept: "+accept)
		b, e := cmd.Output()
		if err, ok := e.(*exec.ExitError); ok {
			return nil, fmt.Errorf("%s: %s", path, err.Stderr)
		}
		return b, e
	}
}
func (g Reader) read(path string, v any) error {
	b, e := g(path, "application/vnd.github+json")
	if e != nil {
		return e
	}
	return json.Unmarshal(b, v)
}

type asset struct {
	Name, Digest string
	ID           int64
}
type release struct {
	PublishedAt       time.Time `json:"published_at"`
	Tag               string    `json:"tag_name"`
	Draft, Prerelease bool
	Assets            []asset
	ID                int64
}
type ref struct {
	Ref, SHA string
	Repo     struct {
		Full string `json:"full_name"`
	}
}
type pull struct {
	Body       string
	Number     int
	Head, Base ref
}

func (g Reader) pulls(c Config) (pull, error) {
	if c.Homebrew.Tap == "" {
		return pull{}, nil
	}
	var found pull
	for page := 1; ; page++ {
		var ps []pull
		if e := g.read(fmt.Sprintf("%s/pulls?state=open&per_page=100&page=%d", c.Homebrew.Tap, page), &ps); e != nil {
			return found, e
		}
		for _, p := range ps {
			legacy := c.Artifacts.Layout == "caelum" && strings.HasPrefix(p.Head.Ref, c.Homebrew.Branch+"-v")
			if p.Head.Ref != c.Homebrew.Branch && !legacy {
				continue
			}
			if found.Number != 0 || p.Head.Repo.Full != c.Homebrew.Tap || p.Head.SHA == "" {
				return found, fmt.Errorf("ambiguous proposal")
			}
			found = p
		}
		if len(ps) < 100 {
			return found, nil
		}
	}
}
func (c Config) parseFormula(b []byte) (Package, error) {
	var p Package
	src := string(b)
	root := "https://github.com/" + c.Repository + "/releases/download/"
	tag := regexp.MustCompile(regexp.QuoteMeta(root) + `(v[\d.]+)/`).FindStringSubmatch(src)
	if tag == nil || !stable.MatchString(tag[1]) {
		return p, fmt.Errorf("unsupported formula")
	}
	p = Package{tag[1], map[string]string{}}
	entries := regexp.MustCompile(`(?m)^\s*url "([^"]+)"\s+sha256 "([a-f0-9]{64})"`).FindAllStringSubmatch(src, -1)
	urls := map[string]string{}
	for _, m := range entries {
		urls[m[1]] = m[2]
	}
	for n, t := range c.Names(p.Tag) {
		if c.Homebrew.Cask != "" && t != "cli" {
			continue
		}
		p.Pins[t] = urls[root+p.Tag+"/"+n]
	}
	for _, r := range c.Homebrew.Resources {
		p.Pins[r.Name] = urls["https://raw.githubusercontent.com/"+c.Repository+"/"+p.Tag+"/"+r.Path]
	}
	if len(entries) != len(p.Pins) || len(urls) != len(entries) {
		return Package{}, fmt.Errorf("ambiguous formula")
	}
	return p, nil
}
func ParseChecksums(b []byte) map[string]string {
	out := map[string]string{}
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		f := strings.Fields(l)
		if len(f) != 2 || !digest.MatchString(f[0]) || out[f[1]] != "" {
			return nil
		}
		out[f[1]] = f[0]
	}
	return out
}
func (g Reader) Observe(c Config, tag string) (s Snapshot) {
	s.Problem = "incomplete evidence"
	fail := func(e error) Snapshot { s.Problem = e.Error(); return s }
	if tag != "" && !stable.MatchString(tag) {
		return fail(fmt.Errorf("invalid stable tag"))
	}
	repo, tap := c.Repository, c.Homebrew.Tap
	var latest, rel release
	if e := g.read(repo+"/releases/latest", &latest); e != nil {
		return fail(e)
	}
	s.Latest = latest.Tag
	rel = latest
	if tag != "" && tag != latest.Tag {
		if e := g.read(repo+"/releases/tags/"+tag, &rel); e != nil {
			return fail(e)
		}
	}
	if !stable.MatchString(rel.Tag) || rel.Draft || rel.Prerelease || tag != "" && tag != rel.Tag {
		return s
	}
	s.Tag = rel.Tag
	s.Published = true
	refs := func() (string, string, error) {
		var a, b ref
		if e := g.read(repo+"/commits/"+s.Tag, &a); e != nil {
			return "", "", e
		}
		if tap == "" {
			return a.SHA, "", nil
		}
		e := g.read(tap+"/commits/HEAD", &b)
		return a.SHA, b.SHA, e
	}
	commit, base, e := refs()
	if e != nil {
		return fail(e)
	}
	if commit == "" || tap != "" && base == "" {
		return s
	}
	s.Commit = commit
	if c.Artifacts.Layout != "" {
		s.Layout, e = g.layout(c, commit, s.Tag)
		if e != nil {
			return fail(e)
		}
	}
	s.TapCommit = base
	s.Assets = map[string]string{}
	s.AssetIDs = map[string]int64{}
	s.Resources = map[string]string{}
	for _, a := range rel.Assets {
		if _, dup := s.Assets[a.Name]; dup {
			return fail(fmt.Errorf("duplicate asset"))
		}
		s.Assets[a.Name] = strings.TrimPrefix(a.Digest, "sha256:")
		s.AssetIDs[a.Name] = a.ID
		if a.Name == c.Artifacts.Checksums {
			b, e := g(fmt.Sprintf("%s/releases/assets/%d", repo, a.ID), "application/octet-stream")
			if e != nil {
				return fail(e)
			}
			if fmt.Sprintf("sha256:%x", sha256.Sum256(b)) == a.Digest {
				s.Checksums = ParseChecksums(b)
			}
		}
	}
	const raw = "application/vnd.github.raw+json"
	for _, r := range c.Homebrew.Resources {
		b, e := g(repo+"/contents/"+r.Path+"?ref="+commit, raw)
		if e != nil {
			return fail(e)
		}
		s.Resources[r.Name] = fmt.Sprintf("%x", sha256.Sum256(b))
	}
	formula := func(sha string) (Package, error) {
		var p Package
		if c.Homebrew.Formula != "" {
			b, e := g(tap+"/contents/"+c.Homebrew.Formula+"?ref="+sha, raw)
			if e != nil {
				return Package{}, e
			}
			if sha == base {
				s.FormulaSource = string(b)
			}
			p, e = c.parseFormula(b)
			if e != nil {
				return Package{}, e
			}
		}
		if c.Homebrew.Cask != "" {
			b, e := g(tap+"/contents/"+c.Homebrew.Cask+"?ref="+sha, raw)
			if e != nil {
				return Package{}, e
			}
			if sha == base {
				s.CaskSource = string(b)
			}
			return c.addCask(p, string(b))
		}
		return p, nil
	}
	if tap != "" {
		s.Tap, e = formula(base)
	}
	if e != nil {
		return fail(e)
	}
	pr, e := g.pulls(c)
	if e != nil {
		return fail(e)
	}
	if pr.Number != 0 {
		s.PR = pr.Number
		s.PRBranch = pr.Head.Ref
		s.PRBody = pr.Body
		s.ProposalCommit = pr.Head.SHA
		s.Proposal, e = formula(pr.Head.SHA)
		if e != nil {
			return fail(e)
		}
	}
	s.PublishedAt = rel.PublishedAt
	s.FirstPending = s.PublishedAt
	if tap != "" && c.Homebrew.QuietPeriod != "" && compare(s.Tap.Tag, s.Tag) < 0 {
		for page := 1; ; page++ {
			var releases []release
			if e := g.read(fmt.Sprintf("%s/releases?per_page=100&page=%d", repo, page), &releases); e != nil {
				return fail(e)
			}
			for _, item := range releases {
				if !item.Draft && !item.Prerelease && stable.MatchString(item.Tag) && compare(item.Tag, s.Tap.Tag) > 0 && compare(item.Tag, s.Tag) <= 0 && item.PublishedAt.Before(s.FirstPending) {
					s.FirstPending = item.PublishedAt
				}
			}
			if len(releases) < 100 {
				break
			}
		}
	}
	a, b, e := refs()
	if e != nil {
		return fail(e)
	}
	current, e := g.pulls(c)
	if e != nil {
		return fail(e)
	}
	var now release
	if e = g.read(repo+"/releases/latest", &now); e != nil {
		return fail(e)
	}
	observed := now
	if rel.Tag != latest.Tag {
		observed = release{}
		if e = g.read(repo+"/releases/tags/"+s.Tag, &observed); e != nil {
			return fail(e)
		}
	}
	s.Stale = a != commit || b != base || current != pr || now.Tag != latest.Tag || now.ID != latest.ID || observed.ID != rel.ID || observed.Tag != rel.Tag || observed.Draft || observed.Prerelease || !slices.Equal(observed.Assets, rel.Assets)
	s.Problem = ""
	s.Observed = time.Now().UTC()
	return s
}
