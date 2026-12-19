package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"github.com/ch55secake/conflux/internal/ledger"
	"io"
	"time"
)

func history(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("history", flag.ContinueOnError)
	var f ledger.Filter
	fs.StringVar(&f.Repository, "repo", "", "repository")
	fs.StringVar(&f.Tag, "tag", "", "tag")
	fs.StringVar(&f.Stage, "stage", "", "stage")
	fs.StringVar(&f.Channel, "channel", "", "channel")
	machine := fs.Bool("json", false, "output JSON")
	if e := fs.Parse(args); e != nil {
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
	for _, r := range rows {
		if _, e = fmt.Fprintf(out, "%s %s %s %s %s %s %s %s\n", r.At.UTC().Format(time.RFC3339), r.Repository, r.Tag, r.Channel, r.Stage, r.State, r.Duration, r.Detail); e != nil {
			return e
		}
	}
	return nil
}
