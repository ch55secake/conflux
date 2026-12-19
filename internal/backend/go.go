// Package backend adapts native packaging tools to a release inventory.
package backend

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ch55secake/conflux/internal/observe"
)

type Run func(context.Context, ...string) error
type Go struct{ Binary, Main, Prepare string }

// Package keeps GoReleaser's build trees separate from the publishable set.
func (g Go) Package(ctx context.Context, c observe.Config, tag, dest string, run Run) error {
	if g.Binary == "" || g.Main == "" || !strings.HasPrefix(tag, "v") || c.Artifacts.Archive != g.Binary+"_{version}_{os}_{arch}.tar.gz" {
		return fmt.Errorf("invalid Go archive contract")
	}
	dir, e := os.MkdirTemp(".", ".conflux-go-")
	if e != nil {
		return e
	}
	defer func() { _ = os.RemoveAll(dir) }()
	if g.Prepare != "" {
		if e = run(ctx, "make", "--", g.Prepare); e != nil {
			return e
		}
	}
	var builds []map[string]any
	for _, t := range c.Artifacts.Targets {
		osName, arch, _ := strings.Cut(t, "/")
		builds = append(builds, map[string]any{"id": osName + "-" + arch, "binary": g.Binary, "main": g.Main, "goos": []string{osName}, "goarch": []string{arch}, "env": []string{"CGO_ENABLED=0"}, "ldflags": []string{"-s -w -X main.version={{.Version}}"}})
	}
	dist := filepath.Join(dir, "dist")
	cfg := map[string]any{"version": 2, "project_name": g.Binary, "dist": dist, "builds": builds, "archives": []any{map[string]any{"formats": []string{"tar.gz"}, "name_template": "{{ .ProjectName }}_{{ .Version }}_{{ .Os }}_{{ .Arch }}"}}, "checksum": map[string]string{"name_template": c.Artifacts.Checksums}}
	b, e := json.Marshal(cfg)
	if e != nil {
		return e
	}
	path := filepath.Join(dir, "goreleaser.yaml")
	if e = os.WriteFile(path, b, 0600); e != nil {
		return e
	}
	if e = run(ctx, "goreleaser", "release", "--skip=publish", "--config", path); e != nil {
		return e
	}
	names := c.Names(tag)
	names[c.Artifacts.Checksums] = ""
	if e = os.Mkdir(dest, 0755); e != nil {
		return e
	}
	for name := range names {
		if filepath.Base(name) != name {
			return fmt.Errorf("invalid output name")
		}
		if e = os.Rename(filepath.Join(dist, name), filepath.Join(dest, name)); e != nil {
			return e
		}
	}
	return nil
}
