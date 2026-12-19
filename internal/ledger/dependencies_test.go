package ledger

import (
	"strings"
	"testing"
	"time"
)

func TestDependencies(t *testing.T) {
	sha := strings.Repeat("a", 40)
	path := t.TempDir() + "/m"
	ps := []Project{{"a/app", "v1", sha, "", []string{"b/lib"}}, {"b/lib", "v1", sha, path, nil}}
	m := Manifest{Schema: 1, Repository: "b/lib", Tag: "v1", Commit: sha, Channel: "stable", Builder: "local", Events: []Event{{Stage: "verify", State: "failed", At: time.Now()}}}
	if e := m.Save(path); e != nil {
		t.Fatal(e)
	}
	order, e := Coordinate(ps)
	if e != nil || order[0].State != "failed" || order[1].State != "blocked" {
		t.Fatal(order, e)
	}
	ps[1].Requires = []string{"a/app"}
	if _, e = Coordinate(ps); e == nil {
		t.Fatal("cycle")
	}
}
