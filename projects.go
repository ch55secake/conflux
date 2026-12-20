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

	"github.com/ch55secake/conflux/internal/observe"
	"github.com/charmbracelet/x/ansi"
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

func fsHas(fs *flag.FlagSet, name string) bool {
	var set bool
	fs.Visit(func(f *flag.Flag) {
		if f.Name == name {
			set = true
		}
	})
	return set
}

// Project lists are explicit so CONFLUX_PROJECTS cannot change the JSON shape
// or the repository selected by an existing single-project command.
func projectStatus(fs *flag.FlagSet, all bool, tag string, machine bool, out, stderr io.Writer, read reader) int {
	if fsHas(fs, "config") || all && fs.NArg() != 0 {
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
	log := output(out)
	table := [][]string{{"REPOSITORY", "GITHUB", "ASSETS", "HOMEBREW", "NEXT"}}
	for _, row := range rows {
		s, r := row.Snapshot, row.Report
		tag, tap := label(s.Tag), label(s.Tap.Tag)
		if !s.Published {
			tag = log.paint(dim, "unknown")
		}
		switch r.Distribution {
		case "already_current":
			tap = log.paint(good, tap)
		case "pending_distribution":
			tap = log.paint(warn, tap)
		case "not_configured":
			tap = log.paint(dim, "-")
		case "unknown":
			if tap == "" {
				tap = "unknown"
			}
			tap = log.paint(dim, tap)
		}
		assets := r.Integrity
		switch assets {
		case "failed":
			assets = log.paint(bad, assets)
		case "unknown":
			assets = log.paint(dim, assets)
		}
		mark, style, next := nextStep(s, r)
		table = append(table, []string{
			log.paint(bold, label(row.Repository)), tag, assets, tap,
			log.paint(style, mark+" "+label(next)),
		})
	}

	return log.table(table)
}

func (log *console) table(table [][]string) error {
	for i, title := range table[0] {
		table[0][i] = log.paint(info, title)
	}
	// Measure visible cells so ANSI escapes never shift a column.
	for col := 0; col < len(table[0])-1; col++ {
		width := 0
		for _, cells := range table {
			width = max(width, ansi.StringWidth(cells[col]))
		}
		for i := range table {
			table[i][col] += strings.Repeat(" ", width-ansi.StringWidth(table[i][col]))
		}
	}
	for _, cells := range table {
		log.line("%s", strings.Join(cells, "  "))
	}
	return log.err
}
