package release

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strings"

	"github.com/Masterminds/semver/v3"
)

type Source struct{ Dir, Commit, Tag string }

// Prepare creates the local lightweight tag and its immutable recovery anchor
// in one Git transaction. It never pushes. Retries check both refs.
func (s Source) Prepare(ctx context.Context) error {
	if !regexp.MustCompile(`^[0-9a-f]{40}$`).MatchString(s.Commit) || !strings.HasPrefix(s.Tag, "v") {
		return fmt.Errorf("invalid release identity")
	}
	if _, e := semver.StrictNewVersion(s.Tag[1:]); e != nil {
		return e
	}
	tag := "refs/tags/" + s.Tag
	pin := "refs/conflux/releases/" + s.Tag
	cmd := func(args ...string) *exec.Cmd {
		return exec.CommandContext(ctx, "git", append([]string{"-C", s.Dir}, args...)...)
	}
	tx := cmd("update-ref", "--stdin")
	tx.Stdin = strings.NewReader(fmt.Sprintf("verify refs/heads/main %s\ncreate %s %s\ncreate %s %s\n", s.Commit, tag, s.Commit, pin, s.Commit))
	b, e := tx.CombinedOutput()
	if e == nil {
		return nil
	}
	if err := s.Check(ctx); err == nil {
		return nil
	}
	return fmt.Errorf("cannot prepare %s: %w: %s", s.Tag, e, b)
}
func (s Source) Check(ctx context.Context) error {
	for _, ref := range []string{"refs/conflux/releases/" + s.Tag, "refs/tags/" + s.Tag} {
		b, e := exec.CommandContext(ctx, "git", "-C", s.Dir, "rev-parse", "--verify", "--end-of-options", ref).Output()
		if e != nil || strings.TrimSpace(string(b)) != s.Commit {
			return fmt.Errorf("missing or changed ref %s", ref)
		}
	}
	return nil
}
