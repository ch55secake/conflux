package brew

import (
	"context"
	"fmt"
	"testing"
)

type sandbox struct {
	head   Head
	writes int
}

func (s *sandbox) Inspect(context.Context, string) (Head, error) { return s.head, nil }
func (s *sandbox) CompareAndPropose(_ context.Context, p Proposal) (int, error) {
	if s.head != p.Expected {
		return 0, fmt.Errorf("stale")
	}
	s.writes++
	if s.head.Number == 0 {
		s.head.Number = 42
	}
	s.head.Owner = p.Owner
	s.head.Commit = fmt.Sprint(s.writes)
	s.head.Version = p.Target
	s.head.Content = p.Digest()
	return s.head.Number, nil
}
func TestRolling(t *testing.T) {
	s := &sandbox{head: Head{Base: "a", Latest: "1.0.1"}}
	p := Proposal{"automation/caelum", "conflux:caelum", "1.0.1", s.head, map[string]string{"Casks/caelum.rb": "1", "Formula/c/caelum-cli.rb": "1"}}
	pass := func(context.Context, map[string]string) error { return nil }
	for _, v := range []string{"1.0.1", "1.0.1", "1.0.2"} {
		p.Target = v
		s.head.Latest = v
		p.Expected = s.head
		for n := range p.Files {
			p.Files[n] = v
		}
		if n, e := p.Apply(t.Context(), s, pass); n != 42 || e != nil {
			t.Fatal(n, e)
		}
	}
	p.Expected = s.head
	p.Files["Casks/caelum.rb"] = "repair"
	if _, e := p.Apply(t.Context(), s, func(context.Context, map[string]string) error { s.head.Commit = "race"; return nil }); e == nil {
		t.Fatal("race")
	}
	p.Expected = s.head
	p.Owner = "foreign"
	if _, e := p.Apply(t.Context(), s, pass); e == nil {
		t.Fatal("foreign update")
	}
	p.Owner = s.head.Owner
	p.Target = "1.0.0"
	if _, e := p.Apply(t.Context(), s, pass); e == nil || s.writes != 2 {
		t.Fatal("downgrade", s.writes)
	}
}
