package backend

import (
	"context"
	"fmt"
	"github.com/ch55secake/conflux/internal/observe"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

func Rust(ctx context.Context, c observe.Config, tag, dest, binary, target string, run Run) error {
	if !strings.HasPrefix(tag, "v") || filepath.Base(tag) != tag || binary == "" || filepath.Base(binary) != binary {
		return fmt.Errorf("invalid native archive inputs")
	}
	for name, t := range c.Names(tag) {
		if t != target {
			continue
		}
		if !strings.HasSuffix(name, ".tar.gz") || filepath.Base(name) != name {
			return fmt.Errorf("invalid archive")
		}
		triple := strings.TrimSuffix(strings.TrimPrefix(name, binary+"-"+tag+"-"), ".tar.gz")
		if e := os.MkdirAll(dest, 0755); e != nil {
			return e
		}
		steps := [][]string{
			{"sh", "-ec", `test "$(rustc +stable -vV | awk '/^host:/ {print $2}')" = "$1"`, "host", triple},
			{"cargo", "+stable", "build", "--release", "--locked"},
			{"bash", ".github/smoke.sh"},
			{"tar", "-czf", filepath.Join(dest, name), "-C", "target/release", binary},
		}
		for _, argv := range steps {
			if e := run(ctx, argv...); e != nil {
				return e
			}
		}
		return nil
	}
	return fmt.Errorf("target %q not in matrix", target)
}
func Aggregate(c observe.Config, tag, dir string) error {
	names := c.Names(tag)
	entries, e := os.ReadDir(dir)
	if e != nil {
		return e
	}
	for _, entry := range entries {
		if !entry.Type().IsRegular() || names[entry.Name()] == "" && entry.Name() != c.Artifacts.Checksums {
			return fmt.Errorf("unexpected matrix entry %s", entry.Name())
		}
	}
	return checksums(dir, c.Artifacts.Checksums, slices.Sorted(maps.Keys(names)))
}
