package backend

import (
	"context"
	"github.com/ch55secake/conflux/internal/observe"
	"os"
	"testing"
)

func TestIzanami(t *testing.T) {
	var c observe.Config
	c.Artifacts.Archive = "izanami-v{version}-{triple}.tar.gz"
	c.Artifacts.Checksums = "SHA256SUMS"
	c.Artifacts.Targets = []string{"linux/amd64", "linux/arm64", "darwin/amd64", "darwin/arm64"}
	d := t.TempDir()
	for i, target := range c.Artifacts.Targets {
		steps := 0
		run := func(_ context.Context, args ...string) error {
			steps++
			if args[0] == "cargo" && args[len(args)-1] != "--locked" {
				t.Fatal(args)
			}
			if args[0] == "tar" {
				return os.WriteFile(args[2], []byte(target), 0600)
			}
			return nil
		}
		if e := Rust(t.Context(), c, "v1.0.0", d, "izanami", target, run); e != nil || steps != 4 {
			t.Fatal(e)
		}
		if (Aggregate(c, "v1.0.0", d) == nil) != (i == 3) {
			t.Fatal("matrix", i)
		}
	}
}
