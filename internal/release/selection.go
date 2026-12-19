package release

import (
	"context"
	"fmt"
	"github.com/Masterminds/semver/v3"
	"github.com/pelletier/go-toml/v2"
	"os/exec"
	"strings"
)

// Baseline selects reachable stable tags numerically. An explicitly supplied
// baseline can raise the floor in a shallow clone, never lower it.
func Baseline(ctx context.Context, dir, floor, omit string) (string, error) {
	b, e := exec.CommandContext(ctx, "git", "-C", dir, "tag", "--merged", "HEAD", "--list", "v*").Output()
	if e != nil {
		return "", e
	}
	var best *semver.Version
	if floor != "" {
		best, e = semver.StrictNewVersion(floor)
		if e != nil {
			return "", e
		}
	}
	for _, tag := range strings.Fields(string(b)) {
		if tag == omit || Channel("stable", tag[1:]) != nil {
			continue
		}
		v, _ := semver.StrictNewVersion(tag[1:])
		if best == nil || v.GreaterThan(best) {
			best = v
		}
	}
	if best == nil {
		return "", nil
	}
	return best.String(), nil
}
func (s Source) Notes(ctx context.Context) (string, error) {
	prev, e := Baseline(ctx, s.Dir, "", s.Tag)
	if e != nil {
		return "", e
	}
	span := s.Commit
	if prev != "" {
		span = "refs/tags/v" + prev + ".." + span
	}
	b, e := exec.CommandContext(ctx, "git", "-C", s.Dir, "log", "--format=%s", span, "--").Output()
	if e != nil {
		return "", e
	}
	return Notes(s.Tag, strings.Split(string(b), "\n")), nil
}
func (s Source) Clean(ctx context.Context) error {
	if e := exec.CommandContext(ctx, "git", "-C", s.Dir, "diff", "--quiet", s.Commit, "--").Run(); e != nil {
		return fmt.Errorf("tracked files differ from pinned source: %w", e)
	}
	return nil
}
func Workspace(manifest, lock []byte, members []string) (string, error) {
	var cfg struct {
		Workspace struct{ Package struct{ Version string } }
	}
	var l struct {
		Package []struct{ Name, Version, Source string }
	}
	if e := toml.Unmarshal(manifest, &cfg); e != nil {
		return "", e
	}
	if e := toml.Unmarshal(lock, &l); e != nil {
		return "", e
	}
	v := cfg.Workspace.Package.Version
	if _, e := semver.StrictNewVersion(v); e != nil {
		return "", e
	}
	for _, member := range members {
		found := false
		for _, p := range l.Package {
			if p.Name == member && p.Source == "" && p.Version == v {
				found = true
			}
		}
		if !found {
			return "", fmt.Errorf("workspace lock mismatch: %s", member)
		}
	}
	return v, nil
}
