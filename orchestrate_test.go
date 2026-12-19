package main

import (
	"github.com/ch55secake/conflux/internal/ledger"
	"io"
	"os"
	"os/exec"
	"testing"
)

func TestReleaseRecovery(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, args := range [][]string{{"init", "-b", "main"}, {"-c", "user.name=test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "initial"}} {
		if e := exec.Command("git", args...).Run(); e != nil {
			t.Fatal(e)
		}
	}
	cfg := `repository = "a/b"
[artifacts]
archive = "app"
checksums = "checksums.txt"
targets = ["linux/amd64"]
[homebrew]
tap = "a/tap"
formula = "Formula/app.rb"
branch = "automation/app"
[release]
build = ["sh","-ec","echo build >> runs"]
package = ["sh","-ec","mkdir dist; cd dist; printf x > app; printf '2d711642b726b04401627ca9fbac32f5c8530fb1903cc4db02258717921a4881  app' > checksums.txt"]
verify = ["sh","-ec","test -f accepted"]`
	if e := os.WriteFile("conflux.toml", []byte(cfg), 0600); e != nil {
		t.Fatal(e)
	}
	call := func(args ...string) error { return orchestrate(t.Context(), args, io.Discard, io.Discard) }
	if call("release", "--latest", "1.0.3", "--apply") == nil {
		t.Fatal("failed probe ignored")
	}
	if e := os.WriteFile("accepted", nil, 0600); e != nil {
		t.Fatal(e)
	}
	if e := call("recover", "--tag", "v1.0.4", "--apply"); e != nil {
		t.Fatal(e)
	}
	m, e := ledger.Read("release.json")
	if e != nil || m.Tag != "v1.0.4" || len(m.Assets) != 2 {
		t.Fatal(m, e)
	}
	b, e := os.ReadFile("runs")
	if e != nil || string(b) != "build\n" {
		t.Fatal("rebuild")
	}
	if call("recover", "--tag", "v1.0.5", "--apply") == nil {
		t.Fatal("new tag")
	}
}
