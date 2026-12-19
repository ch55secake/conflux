package brew

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"go/version"
	"maps"
	"path"
	"strings"
)

type Head struct {
	Base, Commit, Owner, Version, Latest, Content string
	Number                                        int
}

// Store must atomically compare the observed base, branch and latest tag
// before committing the entire set. An empty commit requires branch absence.
type Store interface {
	Inspect(context.Context, string) (Head, error)
	CompareAndPropose(context.Context, Proposal) (int, error)
}
type Proposal struct {
	Branch, Owner, Target string
	Expected              Head
	Files                 map[string]string
}

func (p Proposal) Digest() string {
	b, _ := json.Marshal(p.Files)
	return fmt.Sprintf("%x", sha256.Sum256(b))
}

type Validate func(context.Context, map[string]string) error

func (p Proposal) Apply(ctx context.Context, store Store, validate Validate) (int, error) {
	h := p.Expected
	if h.Base == "" || p.Owner == "" || !strings.HasPrefix(p.Branch, "automation/") || path.Clean(p.Branch) != p.Branch || len(p.Files) == 0 || !semver.MatchString(p.Target) || h.Latest != p.Target {
		return 0, fmt.Errorf("invalid or superseded proposal")
	}
	if h.Commit != "" || h.Number != 0 || h.Owner != "" {
		if h.Owner != p.Owner || h.Commit == "" || h.Number <= 0 || !semver.MatchString(h.Version) || version.Compare("go"+h.Version, "go"+p.Target) > 0 {
			return 0, fmt.Errorf("foreign, incomplete or newer branch")
		}
	}
	for n, v := range p.Files {
		if path.Clean(n) != n || v == "" || !strings.HasSuffix(n, ".rb") || (!strings.HasPrefix(n, "Formula/") && !strings.HasPrefix(n, "Casks/")) {
			return 0, fmt.Errorf("invalid package %s", n)
		}
	}
	p.Files = maps.Clone(p.Files)
	if h.Number > 0 && h.Version == p.Target && h.Content == p.Digest() {
		got, e := store.Inspect(ctx, p.Branch)
		if e != nil {
			return 0, e
		}
		if got != h {
			return 0, fmt.Errorf("stale proposal")
		}
		return h.Number, nil
	}
	if validate == nil {
		return 0, fmt.Errorf("missing package checks")
	}
	if e := validate(ctx, maps.Clone(p.Files)); e != nil {
		return 0, e
	}
	got, e := store.Inspect(ctx, p.Branch)
	if e != nil {
		return 0, e
	}
	if got != h {
		return 0, fmt.Errorf("proposal changed during checks")
	}
	return store.CompareAndPropose(ctx, p)
}
