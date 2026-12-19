package brew

import (
	"context"
	"fmt"
	"strings"
)

// Runner executes in an isolated Homebrew prefix with the candidate tap checked out.
type Runner func(context.Context, ...string) (string, error)
type Package struct {
	Name, Path     string
	VersionCommand []string
	Expected       string
}

func Gate(ctx context.Context, run Runner, packages ...Package) error {
	if len(packages) == 0 {
		return fmt.Errorf("empty proposal")
	}
	for _, p := range packages {
		cask := strings.HasPrefix(p.Path, "Casks/")
		if p.Name == "" || p.Expected == "" || !cask && (!strings.HasPrefix(p.Path, "Formula/") || len(p.VersionCommand) == 0) {
			return fmt.Errorf("invalid package %q", p.Name)
		}
		kind := "--formula"
		if cask {
			kind = "--cask"
		}
		steps := [][]string{{"brew", "style", p.Path}, {"brew", "audit", "--strict", kind, p.Name}, {"brew", "install", kind, p.Name}}
		if !cask {
			steps = append(steps, []string{"brew", "test", p.Name})
		}
		for _, args := range steps {
			if _, e := run(ctx, args...); e != nil {
				return fmt.Errorf("%s %s: %w", p.Name, args[1], e)
			}
		}
		args := p.VersionCommand
		if len(args) == 0 {
			args = []string{"brew", "list", "--versions", kind, p.Name}
		}
		got, e := run(ctx, args...)
		if e != nil {
			return fmt.Errorf("%s version: %w", p.Name, e)
		}
		if strings.TrimSpace(got) != p.Expected {
			return fmt.Errorf("%s: expected %q, got %q", p.Name, p.Expected, got)
		}
	}
	return nil
}
