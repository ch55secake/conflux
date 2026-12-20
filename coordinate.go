package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"github.com/ch55secake/conflux/internal/ledger"
	"github.com/pelletier/go-toml/v2"
	"io"
	"os"
)

func coordinate(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("coordinate", flag.ContinueOnError)
	machine := fs.Bool("json", false, "output JSON")
	if err := parseFlags(fs, args, out); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return fmt.Errorf("%w: conflux coordinate projects.toml", errUsage)
	}
	f, e := os.Open(fs.Arg(0))
	if e != nil {
		return e
	}
	defer func() { _ = f.Close() }()
	var cfg struct{ Projects []ledger.Project }
	if e = toml.NewDecoder(f).DisallowUnknownFields().Decode(&cfg); e != nil {
		return e
	}
	order, e := ledger.Coordinate(cfg.Projects)
	if e != nil {
		return e
	}
	if *machine || !terminal(out) {
		return json.NewEncoder(out).Encode(order)
	}
	log := output(out)
	log.heading("coordinate", "Release order")
	marks := map[string]string{"published": "✓", "ready": "•", "blocked": "!", "failed": "✗"}
	for i, decision := range order {
		log.row(marks[decision.State], fmt.Sprintf("%d. %s", i+1, decision.State), label(decision.Repository+" "+decision.Tag))
	}
	return log.err
}
