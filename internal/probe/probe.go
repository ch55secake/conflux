// Package probe runs trusted packaging commands in disposable installation prefixes.
package probe

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type Plan struct {
	Metadata, Install, Version, Upgrade []string
}

// Check runs on an isolated worker. The metadata and version probes must
// print exactly the expected architecture and product version respectively.
func (p Plan) Check(ctx context.Context, current, previous, arch, version string) error {
	if current == "" || previous == "" || arch == "" || version == "" {
		return fmt.Errorf("missing smoke inputs")
	}
	for _, mode := range []string{"clean", "upgrade"} {
		if err := p.run(ctx, current, previous, arch, version, mode); err != nil {
			return fmt.Errorf("%s: %w", mode, err)
		}
	}
	return nil
}
func (p Plan) run(ctx context.Context, current, previous, arch, version, mode string) error {
	dir, err := os.MkdirTemp("", "conflux-smoke-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	run := func(argv []string, asset, want string) error {
		if len(argv) == 0 {
			return fmt.Errorf("missing probe command")
		}
		path, e := filepath.Abs(asset)
		if e != nil {
			return e
		}
		cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
		cmd.Dir = dir
		cmd.Env = []string{"HOME=" + dir, "TMPDIR=" + dir, "PREFIX=" + dir, "ASSET=" + path, "PATH=" + os.Getenv("PATH")}
		out, e := cmd.Output()
		if e != nil {
			return fmt.Errorf("%s: %w", argv[0], e)
		}
		if want != "" && strings.TrimSpace(string(out)) != want {
			return fmt.Errorf("%s: expected %q, got %q", argv[0], want, out)
		}
		return nil
	}
	if e := run(p.Metadata, current, arch); e != nil {
		return e
	}
	if mode == "upgrade" {
		if e := run(p.Install, previous, ""); e != nil {
			return e
		}
		if e := run(p.Upgrade, current, ""); e != nil {
			return e
		}
	} else if e := run(p.Install, current, ""); e != nil {
		return e
	}
	return run(p.Version, current, version)
}
