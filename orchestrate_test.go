package main

import (
	"bytes"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/ch55secake/conflux/internal/ledger"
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
	var out, progress bytes.Buffer
	call := func(args ...string) error {
		out.Reset()
		progress.Reset()
		return orchestrate(t.Context(), args, &out, &progress)
	}
	t.Setenv("CLICOLOR_FORCE", "1")
	sha, err := exec.Command("git", "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	if err := call("release", "--latest", "1.0.3"); err != nil || out.String() != "a/b v1.0.4 "+string(sha) || progress.Len() != 0 {
		t.Fatal(err, out.String(), progress.String())
	}
	if err := call("release", "--latest", "1.0.3", "--apply"); err == nil || !strings.Contains(err.Error(), "verify failed") || strings.Contains(progress.String(), "ready locally") {
		t.Fatal(err, progress.String())
	}
	if e := os.WriteFile("accepted", nil, 0600); e != nil {
		t.Fatal(e)
	}
	if e := call("recover", "--tag", "v1.0.4", "--apply"); e != nil {
		t.Fatal(e)
	}
	if strings.Count(progress.String(), "already complete") != 3 || !strings.Contains(progress.String(), "ready locally") {
		t.Fatal(progress.String())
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
