package backend

import (
	"context"
	"encoding/json"
	"github.com/ch55secake/conflux/internal/observe"
	"os"
	"strings"
	"testing"
)

func TestNova(t *testing.T) {
	f, e := os.Open("../../examples/nova/conflux.toml")
	if e != nil {
		t.Fatal(e)
	}
	c, e := observe.Load(f)
	_ = f.Close()
	if e != nil {
		t.Fatal(e)
	}
	t.Chdir(t.TempDir())
	prepared := false
	run := func(_ context.Context, args ...string) error {
		if args[0] == "make" {
			prepared = args[2] == "workers"
			return nil
		}
		if !prepared || !strings.Contains(strings.Join(args, " "), "--skip=publish") {
			t.Fatal(args)
		}
		b, e := os.ReadFile(args[len(args)-1])
		if e != nil {
			return e
		}
		var cfg struct {
			Dist   string
			Builds []any
		}
		if e = json.Unmarshal(b, &cfg); e != nil || len(cfg.Builds) != 4 {
			t.Fatal(cfg, e)
		}
		if e = os.Mkdir(cfg.Dist, 0755); e != nil {
			return e
		}
		for _, name := range []string{"checksums.txt", "nova_1.2.3_linux_arm64.tar.gz", "nova_1.2.3_linux_amd64.tar.gz", "nova_1.2.3_darwin_amd64.tar.gz", "nova_1.2.3_darwin_arm64.tar.gz", "artifacts.json"} {
			if e = os.WriteFile(cfg.Dist+"/"+name, nil, 0600); e != nil {
				return e
			}
		}
		return nil
	}
	if e = (Go{"nova", "./cmd/nova", "workers"}).Package(t.Context(), c, "v1.2.3", "dist", run); e != nil {
		t.Fatal(e)
	}
	entries, e := os.ReadDir("dist")
	if e != nil || len(entries) != 5 {
		t.Fatal(entries, e)
	}
}
