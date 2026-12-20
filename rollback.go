package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"github.com/ch55secake/conflux/internal/ledger"
	"github.com/ch55secake/conflux/internal/release"
	"io"
	"strings"
)

func rollback(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("rollback", flag.ContinueOnError)
	dist := fs.Bool("distribution-only", false, "plan same-tag recovery")
	machine := fs.Bool("json", false, "output JSON")
	if e := parseFlags(fs, args, out); e != nil {
		return e
	}
	if fs.NArg() != 2 {
		return fmt.Errorf("%w: conflux rollback current.json prior.json", errUsage)
	}
	a, e := ledger.Read(fs.Arg(0))
	if e != nil {
		return e
	}
	b, e := ledger.Read(fs.Arg(1))
	if e != nil {
		return e
	}
	p, e := release.Rollback(a, b, *dist)
	if e != nil {
		return e
	}
	if *machine || !terminal(out) {
		return json.NewEncoder(out).Encode(p)
	}
	log := output(out)
	log.heading("rollback", p.Repository+" · "+p.Channel)
	log.row("·", "Versions", label(p.From+" → "+p.To))
	log.row("→", "Plan", strings.ReplaceAll(p.Action, "_", " "))
	return log.err
}
