package release

import (
	"os/exec"
	"strings"
	"testing"
)

func repository(t *testing.T) (Source, func(...string) string) {
	d := t.TempDir()
	git := func(args ...string) string {
		cmd := exec.Command("git", append([]string{"-C", d, "-c", "user.name=test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false"}, args...)...)
		b, e := cmd.CombinedOutput()
		if e != nil {
			t.Fatal(string(b), e)
		}
		return strings.TrimSpace(string(b))
	}
	git("init", "-b", "main")
	git("config", "tag.gpgsign", "false")
	git("commit", "--allow-empty", "-m", "first")
	return Source{d, git("rev-parse", "HEAD"), "v1.0.0"}, git
}
func TestPrepare(t *testing.T) {
	s, git := repository(t)
	done := make(chan error, 2)
	for range 2 {
		go func() { done <- s.Prepare(t.Context()) }()
	}
	for range 2 {
		if e := <-done; e != nil {
			t.Fatal(e)
		}
	}
	git("commit", "--allow-empty", "-m", "second")
	if e := s.Prepare(t.Context()); e != nil {
		t.Fatal(e)
	}
	stale := s
	stale.Tag = "v1.0.1"
	if stale.Prepare(t.Context()) == nil {
		t.Fatal("stale")
	}
	git("update-ref", "refs/tags/"+s.Tag, "HEAD")
	if s.Prepare(t.Context()) == nil {
		t.Fatal("moved tag")
	}
}
