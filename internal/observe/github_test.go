package observe

import (
	"encoding/json"
	"flag"
	"fmt"
	"strings"
	"testing"
)

func TestPages(t *testing.T) {
	c, _ := fixture(t)
	g := Reader(func(path, _ string) ([]byte, error) {
		if strings.HasSuffix(path, "page=1") {
			return json.Marshal(make([]pull, 100))
		}
		return []byte(`[{"number":12,"head":{"ref":"automation/nova-formula","sha":"abc","repo":{"full_name":"ch55secake/homebrew-tap"}}}]`), nil
	})
	p, e := g.pulls(c)
	if e != nil || p.Number != 12 {
		t.Fatal(p, e)
	}
}
func TestDenied(t *testing.T) {
	c, _ := fixture(t)
	g := Reader(func(string, string) ([]byte, error) { return nil, fmt.Errorf("403") })
	if r := c.Evaluate(g.Observe(c, "")); r.Action != "blocked" || r.Reason != "403" {
		t.Fatal(r)
	}
}

func TestReplacedAssetDuringObservation(t *testing.T) {
	c, _ := fixture(t)
	c.Homebrew.Tap = ""
	c.Homebrew.Resources = nil
	reads := 0
	g := Reader(func(path, _ string) ([]byte, error) {
		if strings.HasSuffix(path, "releases/latest") {
			reads++
			return json.Marshal(release{ID: 1, Tag: "v1.0.29", Assets: []asset{{ID: int64(reads), Name: "archive"}}})
		}
		return []byte(`{"sha":"abc"}`), nil
	})
	s := g.Observe(c, "")
	if !s.Stale || c.Evaluate(s).Action != "blocked" {
		t.Fatal(s)
	}
}
func TestLiveNova(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	if !*live {
		t.Skip("opt in with -live")
	}
	c, _ := fixture(t)
	s := GitHub(t.Context()).Observe(c, "")
	t.Log(s)
	if c.Evaluate(s).Integrity != "consistent" {
		t.Fatal(s)
	}
}

var live = flag.Bool("live", false, "read live Nova release")
