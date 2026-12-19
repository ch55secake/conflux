package main

import (
	"encoding/json"
	"fmt"
	"github.com/ch55secake/conflux/internal/ledger"
	"github.com/pelletier/go-toml/v2"
	"io"
	"os"
)

func coordinate(args []string, out io.Writer) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: conflux coordinate projects.toml")
	}
	f, e := os.Open(args[0])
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
	return json.NewEncoder(out).Encode(order)
}
