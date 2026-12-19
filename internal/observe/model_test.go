package observe

import (
	"maps"
	"os"
	"strings"
	"testing"
)

func fixture(t *testing.T) (Config, Snapshot) {
	f, e := os.Open("../../examples/nova/conflux.toml")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		if err := f.Close(); err != nil {
			t.Error(err)
		}
	})
	c, e := Load(f)
	if e != nil {
		t.Fatal(e)
	}
	d := strings.Repeat("a", 64)
	s := Snapshot{Tag: "v1.0.29", Latest: "v1.0.29", Published: true, Assets: map[string]string{}, Resources: map[string]string{"boat": d}}
	s.Tap = Package{s.Tag, maps.Clone(s.Resources)}
	for n, target := range c.Names(s.Tag) {
		s.Assets[n] = d
		s.Tap.Pins[target] = d
	}
	s.Checksums = maps.Clone(s.Assets)
	s.Assets["checksums.txt"] = d
	return c, s
}
func TestPlan(t *testing.T) {
	for _, tc := range []struct {
		name, action string
		change       func(*Snapshot)
	}{
		{"current", "none", func(*Snapshot) {}},
		{"partial", "blocked", func(s *Snapshot) { delete(s.Assets, "checksums.txt") }},
		{"unknown", "blocked", func(s *Snapshot) { s.Problem = "403" }},
		{"stale", "blocked", func(s *Snapshot) { s.Stale = true }},
		{"drift", "open_pr", func(s *Snapshot) { delete(s.Tap.Pins, "boat") }},
		{"newer", "none", func(s *Snapshot) { s.Latest = "v1.0.100"; s.Tap.Tag = "v1.0.9" }},
		{"pending", "wait", func(s *Snapshot) { s.PR = 1; s.Proposal = s.Tap; s.Tap.Tag = "v1.0.9" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, s := fixture(t)
			tc.change(&s)
			r := c.Evaluate(s)
			if r.Action != tc.action {
				t.Fatal(r)
			}
		})
	}
}
