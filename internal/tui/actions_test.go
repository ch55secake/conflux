package tui

import (
	tea "charm.land/bubbletea/v2"
	"context"
	"github.com/ch55secake/conflux/internal/ledger"
	"github.com/ch55secake/conflux/internal/observe"
	"os/exec"
	"strings"
	"testing"
)

func TestLocalActions(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, args := range [][]string{{"init", "-b", "main"}, {"-c", "user.name=test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "initial"}} {
		if e := exec.Command("git", args...).Run(); e != nil {
			t.Fatal(e)
		}
	}
	p := project{path: "conflux.toml", name: "a/b", snap: observe.Snapshot{Tag: "v1.0.0", Commit: strings.Repeat("a", 40)}}
	r, why := preview(p, "L")
	if r == nil || r.tag != "v1.0.1" || r.validate(p, true) != nil {
		t.Fatal(why)
	}
	m := ledger.Manifest{Schema: 1, Tag: r.tag, Commit: r.commit, Repository: p.name, Channel: "stable", Builder: "local"}
	if e := m.Save("release.json"); e != nil {
		t.Fatal(e)
	}
	if r.validate(p, true) == nil {
		t.Fatal("duplicate release")
	}
	recover, why := preview(p, "R")
	if recover == nil || recover.tag != m.Tag || recover.commit != m.Commit {
		t.Fatal(why)
	}
}
func TestConfirmation(t *testing.T) {
	p := project{name: "a/b", snap: observe.Snapshot{Tag: "v1.0.0", Commit: "abc"}}
	p.config.Homebrew.Tap = "a/tap"
	calls := 0
	m := &model{projects: []project{p}, execute: func(context.Context, request) string { calls++; return "ok" }}
	key := func(k rune) tea.Cmd { _, cmd := m.Update(tea.KeyPressMsg{Code: k, Text: string(k)}); return cmd }
	key('j')
	key('v')
	key('n')
	if calls != 0 || m.prompt != nil {
		t.Fatal("cancel")
	}
	key('b')
	r := m.prompt
	if r == nil || r.args[3] != "--dry-run" || r.validate(p, false) == nil {
		t.Fatal("scope")
	}
	stale := p
	stale.snap.Stale = true
	if r.validate(stale, true) == nil {
		t.Fatal("stale")
	}
	cmd := key('y')
	if cmd == nil || key('y') != nil || key('v') != nil {
		t.Fatal("duplicate")
	}
	cmd()
	if calls != 1 {
		t.Fatal(calls)
	}
}
