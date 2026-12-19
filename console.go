package main

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/term"
)

// Keep the log append-only: the same hierarchy is readable in a terminal,
// a redirected file, and the expanded log of an Actions job.
type console struct {
	w     io.Writer
	color bool
	err   error
}

func terminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	return ok && term.IsTerminal(f.Fd())
}

func output(w io.Writer) *console {
	force := os.Getenv("CLICOLOR_FORCE")
	color := os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb" &&
		(terminal(w) || force != "" && force != "0" || os.Getenv("GITHUB_ACTIONS") == "true")
	return &console{w: w, color: color}
}

const (
	bold = "1"
	dim  = "2"
	info = "1;36"
	good = "1;32"
	warn = "1;33"
	bad  = "1;31"
)

func (c *console) paint(style, text string) string {
	if !c.color || text == "" {
		return text
	}
	return "\033[" + style + "m" + text + "\033[0m"
}

// Keep remote names and diagnostics from injecting extra log lines or styles.
func label(s string) string { return strings.Join(strings.Fields(ansi.Strip(s)), " ") }

func (c *console) line(format string, args ...any) {
	if c.err == nil {
		_, c.err = fmt.Fprintf(c.w, format+"\n", args...)
	}
}

func (c *console) heading(command, subject string) {
	name := c.paint(info, "◆ conflux")
	if command != "" {
		name += " " + c.paint(bold, command)
	}
	c.line("  %s  %s\n", name, label(subject))
}

func (c *console) row(mark, title, detail string) {
	style := info
	switch mark {
	case "✓":
		style = good
	case "!", "→":
		style = warn
	case "✗":
		style = bad
	case "·", "↷":
		style = dim
	}
	c.line("  %s %s %s", c.paint(style, mark), c.paint(bold, fmt.Sprintf("%-11s", title)), detail)
}

func (c *console) item(title, detail string) {
	c.line("    %s %s %s", c.paint(info, "•"), c.paint(dim, fmt.Sprintf("%-9s", title)), label(detail))
}

func (c *console) result(mark, style, text string, start time.Time) {
	c.line("\n  %s  %s", c.paint(style, mark+" "+label(text)), c.paint(dim, elapsed(time.Since(start))))
}

func elapsed(d time.Duration) string {
	if d < time.Millisecond {
		return "<1ms"
	}
	if d < time.Second {
		return d.Round(time.Millisecond).String()
	}
	return d.Round(100 * time.Millisecond).String()
}

func failure(w io.Writer, err error) {
	c := output(w)
	c.line("  %s  %s", c.paint(bad, "✗ error"), label(err.Error()))
}

func help(w io.Writer) error {
	c := output(w)
	c.heading("", "Publish GitHub releases and track Homebrew updates")
	c.line("  %s  conflux [command] [options]", c.paint(bold, "Usage"))
	c.line("         Run without arguments to open the dashboard.")
	c.line("\n  %s", c.paint(info, "Inspect"))
	c.line("    status      Compare GitHub, checksums and Homebrew")
	c.line("    plan        Show the next distribution step")
	c.line("    verify      Download and hash every release asset")
	c.line("    history     Browse recorded release stages")
	c.line("\n  %s", c.paint(info, "Ship"))
	c.line("    init        Set up conflux.toml for this project")
	c.line("    release     Preview a version or run the release with --apply")
	c.line("    propose     Plan a release PR from conventional commits")
	c.line("    recover     Resume a release or repair Homebrew distribution")
	c.line("    stage       Run one stage from a release manifest")
	c.line("    package     Package Go, Rust, Swift or OCI artifacts")
	c.line("    publish     Check a native build or publish it to a pinned tag")
	c.line("    coordinate  Plan releases across dependencies")
	c.line("    rollback    Plan a rollback to an earlier release")
	c.line("\n  %s", c.paint(info, "Examples"))
	c.line("    conflux plan --config conflux.toml")
	c.line("    conflux verify --tag v1.0.0 --json")
	c.line("    conflux recover --tag v1.0.0 --only homebrew --dry-run")
	return c.err
}
