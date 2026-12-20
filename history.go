package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"github.com/ch55secake/conflux/internal/ledger"
	"io"
)

func history(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("history", flag.ContinueOnError)
	var f ledger.Filter
	fs.StringVar(&f.Repository, "repo", "", "repository")
	fs.StringVar(&f.Tag, "tag", "", "tag")
	fs.StringVar(&f.Stage, "stage", "", "stage")
	fs.StringVar(&f.Channel, "channel", "", "channel")
	machine := fs.Bool("json", false, "output JSON")
	if e := parseFlags(fs, args, out); e != nil {
		return e
	}
	paths := fs.Args()
	if len(paths) == 0 {
		paths = []string{"release.json"}
	}
	rows, e := ledger.History(paths, f)
	if e != nil {
		return e
	}
	if *machine {
		return json.NewEncoder(out).Encode(rows)
	}
	log := output(out)
	log.heading("history", "newest first · UTC")
	if len(rows) == 0 {
		log.line("  No matching release events")
	}
	var last string
	for _, r := range rows {
		group := label(r.Repository + "  " + r.Tag + "  " + r.Channel)
		if group != last {
			log.line("  %s", log.paint(info, group))
			last = group
		}
		mark := map[string]string{"ok": "✓", "failed": "✗", "running": "•"}[r.State]
		state := r.State
		if state == "running" {
			state = "started"
		}
		text := fmt.Sprintf("%s  %-8s", log.paint(dim, r.At.UTC().Format("2006-01-02 15:04:05")), label(state))
		if r.Duration > 0 {
			text += " " + elapsed(r.Duration)
		}
		log.row(mark, label(r.Stage), text)
		if r.Detail != "" {
			log.item("detail", r.Detail)
		}
	}
	return log.err
}
