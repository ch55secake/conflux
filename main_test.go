package main

import (
	"bytes"
	"encoding/json"
	"github.com/ch55secake/conflux/internal/observe"
	"testing"
)

func TestOffline(t *testing.T) {
	read := func(c observe.Config, tag string) observe.Snapshot {
		return observe.Snapshot{Tag: tag, Problem: "offline"}
	}
	args := []string{"plan", "--config", "examples/nova/conflux.toml", "--tag", "v1.0.29"}
	var out bytes.Buffer
	if run(t.Context(), args, &out, &out, read) != 1 || out.String() != "ch55secake/nova v1.0.29 \nGitHub: unknown\nAssets: 0/5 (unknown)\nHomebrew:  unknown\nPR: unknown\nAction: blocked\noffline\n" {
		t.Fatal(out.String())
	}
	out.Reset()
	var result struct{ Report observe.Report }
	if run(t.Context(), append(args, "--json"), &out, &out, read) != 1 || json.Unmarshal(out.Bytes(), &result) != nil || result.Report.Action != "blocked" || result.Report.Reason != "offline" {
		t.Fatal(out.String())
	}
}
func TestTerminalSelection(t *testing.T) {
	if !interactive(nil, true, true, false) || interactive(nil, false, true, false) || interactive(nil, true, false, false) || interactive(nil, true, true, true) || interactive([]string{"status", "--json"}, true, true, false) {
		t.Fatal("incorrect terminal selection")
	}
}
