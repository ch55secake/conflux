package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"github.com/ch55secake/conflux/internal/ledger"
	"github.com/ch55secake/conflux/internal/release"
	"io"
)

func rollback(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("rollback", flag.ContinueOnError)
	dist := fs.Bool("distribution-only", false, "plan same-tag recovery")
	if e := fs.Parse(args); e != nil {
		return e
	}
	if fs.NArg() != 2 {
		return fmt.Errorf("usage: conflux rollback current.json prior.json")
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
	return json.NewEncoder(out).Encode(p)
}
