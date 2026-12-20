package main

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"strings"
	"testing"

	"github.com/ch55secake/conflux/internal/observe"
	"github.com/charmbracelet/x/ansi"
)

func TestOffline(t *testing.T) {
	read := func(c observe.Config, tag string) observe.Snapshot {
		return observe.Snapshot{Tag: tag, Problem: "offline"}
	}
	args := []string{"plan", "--config", "examples/nova/conflux.toml", "--tag", "v1.0.29"}
	var out bytes.Buffer
	if run(t.Context(), args, &out, &out, read) != 1 || !strings.Contains(out.String(), "Blocked: offline") || strings.Contains(out.String(), "✓") {
		t.Fatal(out.String())
	}
	out.Reset()
	var result struct{ Report observe.Report }
	if run(t.Context(), append(args, "--json"), &out, &out, read) != 1 || json.Unmarshal(out.Bytes(), &result) != nil || result.Report.Action != "blocked" || result.Report.Reason != "offline" {
		t.Fatal(out.String())
	}
}

func TestPlanFormats(t *testing.T) {
	read := func(c observe.Config, tag string) observe.Snapshot {
		digest := strings.Repeat("b", 64)
		s := observe.Snapshot{Published: true, Tag: tag, Latest: tag, Commit: "deadbeef", PR: 17,
			Assets: map[string]string{}, Resources: map[string]string{"boat": digest}}
		s.Tap.Tag = "v1.0.0"
		s.Proposal = observe.Package{Tag: tag, Pins: maps.Clone(s.Resources)}
		for file, target := range c.Names(tag) {
			s.Assets[file] = digest
			s.Proposal.Pins[target] = digest
		}
		s.Checksums = maps.Clone(s.Assets)
		s.Assets[c.Artifacts.Checksums] = digest
		return s
	}
	args := []string{"plan", "--config", "examples/nova/conflux.toml", "--tag", "v1.0.1"}
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("CLICOLOR_FORCE", "1")
	t.Setenv("NO_COLOR", "")
	var out bytes.Buffer
	if run(t.Context(), args, &out, &out, read) != 0 || !strings.Contains(out.String(), "\x1b[") {
		t.Fatal(out.String())
	}
	text := ansi.Strip(out.String())
	if !strings.Contains(text, "https://github.com/ch55secake/homebrew-tap/pull/17") ||
		!strings.Contains(text, "Wait for Homebrew PR #17 to merge") || strings.Contains(text, "pending_distribution") {
		t.Fatal(text)
	}
	out.Reset()
	if run(t.Context(), append(args, "--json"), &out, &out, read) != 0 || !json.Valid(out.Bytes()) ||
		!strings.Contains(out.String(), `"Action":"wait"`) {
		t.Fatal(out.String())
	}
	t.Setenv("NO_COLOR", "1")
	out.Reset()
	missing := func(c observe.Config, tag string) observe.Snapshot {
		s := read(c, tag)
		delete(s.Assets, "nova_1.0.1_linux_arm64.tar.gz")
		return s
	}
	if run(t.Context(), args, &out, &out, missing) != 1 || strings.Contains(out.String(), "\x1b") ||
		!strings.Contains(out.String(), "nova_1.0.1_linux_arm64.tar.gz") || !strings.Contains(out.String(), "Blocked:") {
		t.Fatal(out.String())
	}
}

func TestHelp(t *testing.T) {
	t.Setenv("CONFLUX_PROJECTS", "missing")
	t.Setenv("NO_COLOR", "1")
	helpText := func(args ...string) string {
		t.Helper()
		var out, stderr bytes.Buffer
		if code := run(t.Context(), args, &out, &stderr, nil); code != 0 || stderr.Len() != 0 || !strings.Contains(out.String(), "Usage") {
			t.Fatalf("%v: exit %d, stdout %q, stderr %q", args, code, &out, &stderr)
		}
		return out.String()
	}
	root := helpText("help")
	if root != helpText("--help") || !strings.Contains(root, "conflux status") {
		t.Fatal(root)
	}
	for _, cmd := range commands {
		h := helpText(cmd.name, "--help")
		if h != helpText("help", cmd.name) || !strings.Contains(h, "conflux "+cmd.name+" ") {
			t.Fatal(h)
		}
	}
}

func TestCommandStreams(t *testing.T) {
	var out, stderr bytes.Buffer
	args := []string{"publish", "--source-only", "--repo", "a/b", "--tag", "v1.2.3", "--commit", strings.Repeat("a", 40)}
	if code := run(t.Context(), args, &out, &stderr, nil); code != 0 || stderr.Len() != 0 || !strings.Contains(out.String(), "Ready to publish") {
		t.Fatal(code, out.String(), stderr.String())
	}
	for _, args := range [][]string{{"unknown"}, {"status", "--bad"}, {"status", "--all", "--config", "conflux.toml"}, {"status", "examples/nova", "--json"}} {
		out.Reset()
		stderr.Reset()
		if code := run(t.Context(), args, &out, &stderr, nil); code != 2 || out.Len() != 0 || stderr.Len() == 0 {
			t.Fatal(args, code, out.String(), stderr.String())
		}
	}
}

func TestProjectStatus(t *testing.T) {
	t.Setenv("CONFLUX_PROJECTS", "examples/nova"+string(os.PathListSeparator)+"examples/helios/conflux.toml")
	read := func(c observe.Config, tag string) observe.Snapshot {
		if c.Repository == "ch55secake/nova" {
			return observe.Snapshot{Problem: "offline"}
		}
		digest := strings.Repeat("a", 64)
		s := observe.Snapshot{Tag: tag, Latest: tag, Published: true, Checksums: map[string]string{}, Assets: map[string]string{c.Artifacts.Checksums: digest}}
		s.Tap = observe.Package{Tag: tag, Pins: map[string]string{}}
		for file, role := range c.Names(tag) {
			s.Checksums[file], s.Assets[file], s.Tap.Pins[role] = digest, digest, digest
		}
		return s
	}
	var out, stderr bytes.Buffer
	status := func(want int, args ...string) {
		t.Helper()
		out.Reset()
		if code := run(t.Context(), append([]string{"status", "--tag", "v1.0.1"}, args...), &out, &stderr, read); code != want || stderr.Len() != 0 {
			t.Fatal(args, code, out.String(), stderr.String())
		}
	}
	status(1, "examples/nova", "examples/helios/conflux.toml")
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 3 || !strings.Contains(lines[1], "Blocked: offline") || !strings.Contains(lines[2], "No action needed") {
		t.Fatal(lines)
	}
	status(1, "--all", "--json")
	var rows []inspection
	if json.Unmarshal(out.Bytes(), &rows) != nil || len(rows) != 2 || rows[0].Report.Action != "blocked" || rows[1].Snapshot.Tag != "v1.0.1" {
		t.Fatal(out.String())
	}
	status(0, "--json", "--config", "examples/helios/conflux.toml")
	var single inspection
	if json.Unmarshal(out.Bytes(), &single) != nil || single.Repository != "ch55secake/helios" {
		t.Fatal(out.String())
	}
}

func TestStatusTableColor(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("CLICOLOR_FORCE", "1")
	t.Setenv("NO_COLOR", "")
	s := observe.Snapshot{Published: true, Tag: "v1.2.3", Tap: observe.Package{Tag: "v1.2.3"}}
	rows := []inspection{
		{Repository: "a/cli", Snapshot: s, Report: observe.Report{Integrity: "consistent", Distribution: "already_current", Action: "none"}},
		{Repository: "org/longer-name", Snapshot: s, Report: observe.Report{Integrity: "consistent", Distribution: "pending_distribution", Action: "open_pr"}},
		{Repository: "b/tool", Report: observe.Report{Integrity: "unknown", Distribution: "unknown", Action: "blocked", Reason: "offline"}},
	}
	var out bytes.Buffer
	if err := projectTable(&out, rows); err != nil {
		t.Fatal(err)
	}
	colored := out.String()
	for _, cue := range []string{"\x1b[1;32m✓", "\x1b[1;33m→", "\x1b[1;31m✗"} {
		if !strings.Contains(colored, cue) {
			t.Fatalf("missing %q in %q", cue, colored)
		}
	}
	t.Setenv("NO_COLOR", "1")
	out.Reset()
	if err := projectTable(&out, rows); err != nil || out.String() != ansi.Strip(colored) {
		t.Fatalf("color changed the layout: %v\n%q\n%q", err, colored, out.String())
	}
	lines := strings.Split(out.String(), "\n")
	for i, mark := range []string{"✓", "→", "✗"} {
		if strings.Index(lines[i+1], mark) != strings.Index(lines[0], "NEXT") {
			t.Fatal(out.String())
		}
	}
}
