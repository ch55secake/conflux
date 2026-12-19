package release

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/ch55secake/conflux/internal/ledger"
)

var stages = []string{"prepare", "build", "package", "verify", "publish"}

type Step func(context.Context, ledger.Manifest) error
type Pipeline struct {
	Path, Assets string
	Steps        map[string]Step
}

// Script runs trusted argv directly in a caller-provided pinned checkout.
func Script(dir string, argv []string) Step {
	return func(ctx context.Context, m ledger.Manifest) error {
		if len(argv) == 0 {
			return fmt.Errorf("missing command")
		}
		args, e := route(m, argv, os.Getenv("GITHUB_ACTIONS") == "true")
		if e != nil {
			return e
		}
		cmd := exec.CommandContext(ctx, args[0], args[1:]...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "RELEASE_TAG="+m.Tag, "RELEASE_COMMIT="+m.Commit)
		cmd.Stdout = os.Stderr
		cmd.Stderr = os.Stderr
		return cmd.Run()
	}
}

func route(m ledger.Manifest, argv []string, actions bool) ([]string, error) {
	switch m.Builder {
	case "local":
		return argv, nil
	case "actions":
		if !actions {
			return nil, fmt.Errorf("executor requires a GitHub Actions runner")
		}
		return argv, nil
	case "nova":
		return append([]string{"nova", "run", "--", "env", "RELEASE_TAG=" + m.Tag, "RELEASE_COMMIT=" + m.Commit}, argv...), nil
	default:
		return nil, fmt.Errorf("unsupported executor %q", m.Builder)
	}
}

// Run executes one step under a per-manifest lock. A completed step is
// idempotent; once packaged, reuse always rechecks the entire inventory.
func (p Pipeline) Run(ctx context.Context, stage string) error {
	lock := filepath.Clean(p.Path) + ".lock"
	if e := os.Mkdir(lock, 0700); e != nil {
		return e
	}
	defer func() { _ = os.Remove(lock) }()
	m, e := ledger.Read(p.Path)
	if e != nil {
		return e
	}
	done := map[string]bool{}
	for _, event := range m.Events {
		done[event.Stage] = event.State == "ok"
	}
	if done["promotion"] && len(m.Assets) > 0 {
		done["build"] = true
		done["package"] = true
	}
	if done["package"] {
		if e = m.Check(p.Assets); e != nil {
			return e
		}
	}
	for _, name := range stages {
		if name == stage {
			if done[name] {
				return nil
			}
			step := p.Steps[name]
			if step == nil {
				return fmt.Errorf("missing %s handler", stage)
			}
			record := func(state, detail string) error {
				m.Events = append(m.Events, ledger.Event{At: time.Now().UTC(), Stage: stage, State: state, Detail: detail})
				return m.Save(p.Path)
			}
			if e = record("running", ""); e != nil {
				return e
			}
			e = step(ctx, m)
			if e == nil && stage == "package" && len(m.Assets) == 0 {
				m.Assets, e = inventory(p.Assets, m.Expected)
			}
			if e == nil && (stage == "package" || stage == "verify") {
				e = m.Check(p.Assets)
			}
			if e != nil {
				if saveErr := record("failed", e.Error()); saveErr != nil {
					return fmt.Errorf("%w; saving failure: %v", e, saveErr)
				}
				return e
			}
			return record("ok", "")
		}
		if !done[name] {
			return fmt.Errorf("%s requires %s", stage, name)
		}
	}
	return fmt.Errorf("unknown stage %q", stage)
}
