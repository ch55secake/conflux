package main

import (
	"bytes"
	"encoding/json"
	"maps"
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
func TestTerminalSelection(t *testing.T) {
	if !interactive(nil, true, true, false) || interactive(nil, false, true, false) || interactive(nil, true, false, false) || interactive(nil, true, true, true) || interactive([]string{"status", "--json"}, true, true, false) {
		t.Fatal("incorrect terminal selection")
	}
}
