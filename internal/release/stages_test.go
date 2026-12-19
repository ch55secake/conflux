package release

import (
	"context"
	"crypto/sha256"
	"fmt"
	"github.com/ch55secake/conflux/internal/ledger"
	"os"
	"strings"
	"testing"
)

func TestResume(t *testing.T) {
	p := Pipeline{t.TempDir() + "/state.json", t.TempDir(), map[string]Step{}}
	m := ledger.Manifest{Schema: ledger.Schema, Repository: "a/b", Tag: "v1.0.0", Commit: strings.Repeat("a", 40), Builder: "local", Channel: "stable", Assets: map[string]string{"app": fmt.Sprintf("%x", sha256.Sum256([]byte("v1.0.0")))}}
	if e := m.Save(p.Path); e != nil {
		t.Fatal(e)
	}
	counts := map[string]int{}
	for _, stage := range stages {
		p.Steps[stage] = func(ctx context.Context, m ledger.Manifest) error {
			counts[stage]++
			if stage == "verify" && counts[stage] == 1 {
				return fmt.Errorf("smoke failure")
			}
			if stage == "package" {
				return Script(p.Assets, []string{"sh", "-c", `printf %s "$RELEASE_TAG" > app`})(ctx, m)
			}
			return nil
		}
	}
	for range 2 {
		for _, stage := range stages {
			e := p.Run(t.Context(), stage)
			if e != nil && stage == "verify" && counts[stage] == 1 {
				break
			}
			if e != nil {
				t.Fatal(e)
			}
		}
	}
	if counts["build"] != 1 || counts["publish"] != 1 || counts["verify"] != 2 {
		t.Fatal(counts)
	}
	if e := os.WriteFile(p.Assets+"/app", nil, 0600); e != nil {
		t.Fatal(e)
	}
	if p.Run(t.Context(), "publish") == nil {
		t.Fatal("changed asset reused")
	}
}
