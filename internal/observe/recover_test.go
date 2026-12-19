package observe

import (
	"context"
	"crypto/sha256"
	"fmt"
	"github.com/ch55secake/conflux/internal/brew"
	"io"
	"strings"
	"testing"
)

type fakeTap struct {
	head  brew.Head
	count int
}

func (f *fakeTap) Inspect(context.Context, string) (brew.Head, error) { return f.head, nil }
func (f *fakeTap) CompareAndPropose(_ context.Context, p brew.Proposal) (int, error) {
	f.count++
	return 7, nil
}
func TestRecovery(t *testing.T) {
	c, s := fixture(t)
	s.Tap.Tag = "v1.0.28"
	s.Commit = "source"
	s.TapCommit = "tap"
	s.AssetIDs = map[string]int64{}
	d := fmt.Sprintf("%x", sha256.Sum256([]byte("ok")))
	for n := range s.Assets {
		s.Assets[n] = d
		s.AssetIDs[n] = 1
		if n != "checksums.txt" {
			s.Checksums[n] = d
		}
	}
	for n := range c.Names(s.Tap.Tag) {
		s.FormulaSource += fmt.Sprintf("url \"https://github.com/ch55secake/nova/releases/download/v1.0.28/%s\"\nsha256 \"%s\"\n", n, d)
	}
	s.FormulaSource += fmt.Sprintf("url \"https://raw.githubusercontent.com/ch55secake/nova/v1.0.28/contrib/providers/boat.py\"\nsha256 \"%s\"\n", d)
	get := func(_ int64, w io.Writer) error { _, e := io.WriteString(w, "ok"); return e }
	r, files := c.RecoverHomebrew(t.Context(), s, get, nil, nil, nil)
	if r.Action != "open_pr" || strings.Count(files[c.Homebrew.Formula], "v1.0.29") != 5 {
		t.Fatal(r, files)
	}
	f := &fakeTap{head: brew.Head{Base: "tap", Latest: "1.0.29"}}
	gate := func(context.Context, map[string]string) error { return nil }
	r, _ = c.RecoverHomebrew(t.Context(), s, get, f, gate, nil)
	if r.Action != "wait" || f.count != 1 {
		t.Fatal(r)
	}
	s.PR = 7
	s.Proposal = Package{s.Tag, map[string]string{"boat": s.Resources["boat"]}}
	for _, key := range c.Names(s.Tag) {
		s.Proposal.Pins[key] = d
	}
	r, _ = c.RecoverHomebrew(t.Context(), s, get, f, gate, nil)
	if r.Action != "wait" || f.count != 1 {
		t.Fatal("duplicate", r)
	}
	delete(s.Assets, "checksums.txt")
	r, _ = c.RecoverHomebrew(t.Context(), s, get, f, gate, nil)
	if r.Action != "blocked" || f.count != 1 {
		t.Fatal("corrupt", r)
	}
}
