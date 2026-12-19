package observe

import (
	"fmt"
	"github.com/ch55secake/conflux/internal/brew"
	"github.com/pelletier/go-toml/v2"
	"go/version"
	"io"
	"maps"
	"regexp"
	"strings"
	"time"
)

type Config struct {
	Cargo   struct{ Members []string }
	Release struct {
		Build, Package, Verify []string
		Executor               string
	}
	Repository string
	Artifacts  struct {
		Layout                        string
		GitHubDigests                 bool `toml:"github_digests"`
		Files                         map[string]string
		Archive, Checksums, Signature string
		Targets                       []string
	}
	Homebrew struct {
		Cask                 string
		QuietPeriod          string `toml:"quiet_period"`
		MaximumDelay         string `toml:"maximum_delay"`
		Tap, Formula, Branch string
		Resources            []struct{ Name, Path string }
	}
}

var stable = regexp.MustCompile(`^v(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$`)
var digest = regexp.MustCompile(`^[a-f0-9]{64}$`)

func Load(r io.Reader) (Config, error) {
	var c Config
	if err := toml.NewDecoder(r).DisallowUnknownFields().Decode(&c); err != nil {
		return c, err
	}
	h := c.Homebrew
	repo := regexp.MustCompile(`^[\w.-]+/[\w.-]+$`)
	hasTap := h.Tap != "" || h.Formula != "" || h.Cask != "" || h.Branch != "" || len(h.Resources) > 0
	if !repo.MatchString(c.Repository) || hasTap && (!repo.MatchString(h.Tap) || h.Formula == "" && h.Cask == "" || h.Branch == "") || len(c.Artifacts.Targets)+len(c.Artifacts.Files) == 0 {
		return c, fmt.Errorf("incomplete configuration")
	}
	if c.Artifacts.GitHubDigests == (c.Artifacts.Checksums != "") || c.Artifacts.GitHubDigests && c.Artifacts.Signature != "" {
		return c, fmt.Errorf("choose a checksum file or GitHub digests")
	}
	for _, t := range c.Artifacts.Targets {
		if !repo.MatchString(t) {
			return c, fmt.Errorf("invalid target %q", t)
		}
	}
	for _, r := range h.Resources {
		if r.Name == "" || r.Path == "" {
			return c, fmt.Errorf("invalid resource")
		}
	}
	if len(c.Names("v1.0.0")) != len(c.Artifacts.Targets)+len(c.Artifacts.Files) || len(c.Artifacts.Targets) > 0 && c.Artifacts.Archive == "" {
		return c, fmt.Errorf("invalid archive template")
	}
	if sig := c.Artifacts.Signature; sig != "" && sig != c.Artifacts.Checksums+".sig" {
		return c, fmt.Errorf("expected detached checksum signature")
	}
	return c, nil
}
func (c Config) Names(tag string) map[string]string {
	out := map[string]string{}
	for role, n := range c.Artifacts.Files {
		out[strings.ReplaceAll(n, "{version}", strings.TrimPrefix(tag, "v"))] = role
	}
	for _, t := range c.Artifacts.Targets {
		os, arch, _ := strings.Cut(t, "/")
		triple := map[string]string{"amd64": "x86_64", "arm64": "aarch64"}[arch] + map[string]string{"darwin": "-apple-darwin", "linux": "-unknown-linux-gnu"}[os]
		n := strings.NewReplacer("{version}", strings.TrimPrefix(tag, "v"), "{os}", os, "{arch}", arch, "{triple}", triple).Replace(c.Artifacts.Archive)
		out[n] = t
	}
	return out
}

type Package struct {
	Tag  string
	Pins map[string]string
}
type Snapshot struct {
	PRBranch, PRBody                        string `json:"-"`
	Layout                                  map[string]string
	CaskSource                              string `json:"-"`
	FormulaSource                           string `json:"-"`
	ProposalCommit                          string
	Observed, FirstPending, PublishedAt     time.Time
	AssetIDs                                map[string]int64
	Tag, Latest, Commit, TapCommit, Problem string
	Published, Stale                        bool
	Assets, Checksums, Resources            map[string]string
	Tap, Proposal                           Package
	PR                                      int
}
type Report struct{ Publication, Integrity, Distribution, Action, Reason string }

func compare(a, b string) int { return version.Compare("go"+a[1:], "go"+b[1:]) }
func (c Config) Evaluate(s Snapshot) Report {
	r := Report{"unknown", "unknown", "unknown", "blocked", s.Problem}
	if !s.Published || !stable.MatchString(s.Tag) {
		return r
	}
	r.Publication = "published"
	if s.Stale {
		r.Reason = "stale snapshot"
		return r
	}
	if s.Problem != "" {
		return r
	}
	names := c.Names(s.Tag)
	if s.Layout != nil {
		names = s.Layout
	}
	r.Integrity = "failed"
	r.Reason = "incomplete or inconsistent release inventory"
	extra := 0
	if !c.Artifacts.GitHubDigests {
		if len(s.Checksums) != len(names) || !digest.MatchString(s.Assets[c.Artifacts.Checksums]) {
			return r
		}
		extra++
	}
	if sig := c.Artifacts.Signature; sig != "" {
		if !digest.MatchString(s.Assets[sig]) {
			return r
		}
		extra++
	}
	if len(s.Assets) != len(names)+extra {
		return r
	}
	want := map[string]string{}
	for n, t := range names {
		if !digest.MatchString(s.Assets[n]) || !c.Artifacts.GitHubDigests && s.Assets[n] != s.Checksums[n] {
			return r
		}
		if c.Homebrew.Cask == "" || t == "cli" || t == "desktop" {
			want[t] = s.Assets[n]
		}
	}
	r.Integrity = "consistent"
	if c.Homebrew.Tap == "" {
		r.Distribution = "not_configured"
		r.Action = "none"
		r.Reason = ""
		return r
	}
	r.Reason = "missing distribution evidence"
	for _, res := range c.Homebrew.Resources {
		if !digest.MatchString(s.Resources[res.Name]) {
			return r
		}
		want[res.Name] = s.Resources[res.Name]
	}
	if !stable.MatchString(s.Latest) || !stable.MatchString(s.Tap.Tag) || s.PR != 0 && !stable.MatchString(s.Proposal.Tag) {
		return r
	}
	r.Reason = ""
	if compare(s.Latest, s.Tag) > 0 || compare(s.Tap.Tag, s.Tag) > 0 || s.PR != 0 && compare(s.Proposal.Tag, s.Tag) > 0 {
		r.Distribution = "superseded"
		r.Action = "none"
		return r
	}
	matches := func(p Package) bool { return p.Tag == s.Tag && maps.Equal(want, p.Pins) }
	if matches(s.Tap) {
		r.Distribution = "already_current"
		r.Action = "none"
		return r
	}
	r.Distribution = "pending_distribution"
	h := c.Homebrew
	if h.QuietPeriod != "" || h.MaximumDelay != "" {
		w, e := (brew.Policy{Quiet: h.QuietPeriod, Maximum: h.MaximumDelay}).Schedule(s.FirstPending, s.PublishedAt)
		if e != nil || s.Observed.Before(s.PublishedAt) {
			r.Reason = "invalid batch timing"
			return r
		}
		if !w.Ready(s.Observed) {
			r.Action = "wait"
			r.Reason = "batch due " + w.Due.UTC().Format(time.RFC3339)
			return r
		}
	}
	r.Action = "open_pr"
	if s.PR != 0 {
		r.Action = "update_pr"
		if matches(s.Proposal) {
			r.Action = "wait"
		}
	}
	return r
}
