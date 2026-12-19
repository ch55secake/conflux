package release

import (
	"os"
	"strings"
	"testing"
)

func TestPinnedSelection(t *testing.T) {
	s, git := repository(t)
	git("tag", "v1.0.9")
	git("tag", "v1.0.10")
	git("tag", "v2.0.0-beta.1")
	if e := os.WriteFile(s.Dir+"/app", []byte("ok"), 0600); e != nil {
		t.Fatal(e)
	}
	git("add", "app")
	git("commit", "-m", "feat: ship")
	s.Commit = git("rev-parse", "HEAD")
	s.Tag = "v1.0.11"
	base, e := Baseline(t.Context(), s.Dir, "1.0.1", "")
	if e != nil || base != "1.0.10" {
		t.Fatal(base, e)
	}
	notes, e := s.Notes(t.Context())
	if e != nil || !strings.Contains(notes, "feat: ship") || strings.Contains(notes, "first") {
		t.Fatal(notes, e)
	}
	if e = os.WriteFile(s.Dir+"/app", nil, 0600); e != nil {
		t.Fatal(e)
	}
	if s.Clean(t.Context()) == nil {
		t.Fatal("tracked drift")
	}
}
func TestDeliberateWorkspace(t *testing.T) {
	m := []byte("[workspace.package]\nversion = \"1.1.0\"\n")
	l := []byte("[[package]]\nname = \"cli\"\nversion = \"1.1.0\"\n")
	if v, e := Workspace(m, l, []string{"cli"}); e != nil || v != "1.1.0" {
		t.Fatal(v, e)
	}
	if _, e := Workspace(m, l, []string{"other"}); e == nil {
		t.Fatal("missing member")
	}
}
