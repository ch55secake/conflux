package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"text/tabwriter"

	"github.com/ch55secake/conflux/internal/observe"
)

type inspection struct {
	Repository string
	Snapshot   observe.Snapshot
	Report     observe.Report
	Preview    map[string]string `json:",omitempty"`
}

func loadConfig(path string) (observe.Config, error) {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) && path == "conflux.toml" {
		return observe.Config{}, fmt.Errorf("%w; run conflux init or pass --config PATH", err)
	}
	if err != nil {
		return observe.Config{}, err
	}
	defer func() { _ = f.Close() }()
	cfg, err := observe.Load(f)
	if err != nil {
		return cfg, fmt.Errorf("%s: %w", path, err)
	}
	return cfg, nil
}

// Project lists are explicit so CONFLUX_PROJECTS cannot change the JSON shape
// or the repository selected by an existing single-project command.
func projectStatus(fs *flag.FlagSet, all bool, tag string, machine bool, out, stderr io.Writer, read reader) int {
	var configured bool
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "config" {
			configured = true
		}
	})
	if configured || all && fs.NArg() != 0 {
		failure(stderr, fmt.Errorf("choose one of --config, --all or project paths"))
		return 2
	}
	paths := fs.Args()
	if all {
		paths = filepath.SplitList(os.Getenv("CONFLUX_PROJECTS"))
		if len(paths) == 0 {
			failure(stderr, fmt.Errorf("set CONFLUX_PROJECTS or pass project paths to conflux status"))
			return 2
		}
	}
	configs := make([]observe.Config, len(paths))
	for i, path := range paths {
		if strings.HasPrefix(path, "-") {
			failure(stderr, fmt.Errorf("put flags before project paths: conflux status --json [project ...]"))
			return 2
		}
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			path = filepath.Join(path, "conflux.toml")
		}
		cfg, err := loadConfig(path)
		if err != nil {
			failure(stderr, err)
			return 2
		}
		configs[i] = cfg
	}

	// Bound concurrent gh calls and keep the requested order in both formats.
	rows := make([]inspection, len(configs))
	var group sync.WaitGroup
	slots := make(chan struct{}, 4)
	for i, cfg := range configs {
		slots <- struct{}{}
		group.Go(func() {
			defer func() { <-slots }()
			s := read(cfg, tag)
			rows[i] = inspection{Repository: cfg.Repository, Snapshot: s, Report: cfg.Evaluate(s)}
		})
	}
	group.Wait()
	if machine {
		if err := json.NewEncoder(out).Encode(rows); err != nil {
			return 1
		}
	} else if err := projectTable(out, rows); err != nil {
		return 1
	}
	for _, row := range rows {
		if row.Report.Action == "blocked" {
			return 1
		}
	}
	return 0
}

func projectTable(out io.Writer, rows []inspection) error {
	table := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	log := output(table)
	log.line("REPOSITORY\tGITHUB\tASSETS\tHOMEBREW\tNEXT")
	for _, row := range rows {
		s, r := row.Snapshot, row.Report
		tag, tap := s.Tag, s.Tap.Tag
		if !s.Published {
			tag = "unknown"
		}
		if tap == "" {
			tap = "-"
		}
		_, _, next := nextStep(s, r)
		log.line("%s\t%s\t%s\t%s\t%s", label(row.Repository), label(tag), r.Integrity, label(tap), label(next))
	}
	if log.err != nil {
		return log.err
	}
	return table.Flush()
}
