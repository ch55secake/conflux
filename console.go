package main

import (
	"flag"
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

var commands = []struct{ name, syntax, description string }{
	{"releases", "[flags]", "List the latest releases across your GitHub projects"},
	{"deployments", "[flags]", "Show verified applies, image pins and drift checks"},
	{"status", "[flags] [project ...]", "Compare GitHub releases, assets and Homebrew versions"},
	{"plan", "[flags]", "Show the next distribution step"},
	{"verify", "[flags]", "Download and hash every release asset"},
	{"history", "[flags] [manifest ...]", "List recorded release stages, newest first"},
	{"init", "[flags]", "Create a conflux.toml for this project"},
	{"propose", "[flags]", "Plan a release PR from Conventional Commits"},
	{"release", "[flags]", "Preview the next version or run the release with --apply"},
	{"package", "<go|rust|swift|aggregate|oci> [flags]", "Build release archives or copy an OCI image"},
	{"publish", "--repo OWNER/REPO --tag TAG --commit SHA [flags]", "Check finished assets or publish them to a pinned tag"},
	{"recover", "--tag TAG [flags]", "Resume a release or repair Homebrew distribution"},
	{"stage", "<prepare|build|package|verify|publish> [flags] [-- command]", "Run one stage from a release manifest"},
	{"coordinate", "[flags] projects.toml", "Plan releases in dependency order"},
	{"rollback", "[flags] current.json prior.json", "Plan a rollback to an earlier release"},
}

func help(w io.Writer) error {
	c := output(w)
	c.heading("", "Publish GitHub releases and track Homebrew updates")
	c.line("  %s  conflux [command] [flags]", c.paint(bold, "Usage"))
	c.line("         Run conflux on its own for the release overview.")
	for _, cmd := range commands {
		switch cmd.name {
		case "releases":
			c.line("\n  %s", c.paint(info, "Inspect"))
		case "init":
			c.line("\n  %s", c.paint(info, "Ship"))
		}
		c.line("    %s %s", c.paint(bold, fmt.Sprintf("%-11s", cmd.name)), cmd.description)
	}
	c.line("\n  %s", c.paint(info, "Flags"))
	c.line("    %s     Show help", c.paint(bold, "-h, --help"))
	c.line("    %s  Print the installed version", c.paint(bold, "-v, --version"))
	c.line("\n  %s", c.paint(info, "Examples"))
	c.line("    %s --owner my-org", c.paint(bold, "conflux releases"))
	c.line("    %s", c.paint(bold, "conflux status"))
	c.line("    %s . ../another-project", c.paint(bold, "conflux status"))
	c.line("    %s --tag v1.0.0 --json", c.paint(bold, "conflux verify"))
	c.line("    %s --tag v1.0.0 --only homebrew --dry-run", c.paint(bold, "conflux recover"))
	c.line("\n  Run %s for command details.", c.paint(bold, "conflux <command> --help"))
	return c.err
}

var errUsage = fmt.Errorf("invalid usage")

func commandTarget(args []string) (string, []string) {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return "", args
	}
	return args[0], args[1:]
}

// Keep flag's diagnostics out of stdout and handle help before running any work.
func parseFlags(fs *flag.FlagSet, args []string, out io.Writer) error {
	fs.SetOutput(io.Discard)
	err := fs.Parse(args)
	if err == nil {
		return nil
	}
	if err != flag.ErrHelp {
		return fmt.Errorf("%w: %v; run conflux %s --help", errUsage, err, fs.Name())
	}
	c := output(out)
	for _, cmd := range commands {
		if cmd.name == fs.Name() {
			c.heading(cmd.name, cmd.description)
			c.line("  %s  conflux %s %s", c.paint(bold, "Usage"), cmd.name, cmd.syntax)
			break
		}
	}
	switch fs.Name() {
	case "releases":
		c.line("\n  Scans your GitHub repositories and organizations using gh. No checkout required.")
	case "status":
		c.line("\n  Without a local conflux.toml, show the GitHub release overview.")
		c.line("  Pass directories or TOML files for a summary table. Put flags before paths.")
	case "recover":
		c.line("         conflux recover --tag TAG --only homebrew --dry-run [--json]")
		c.line("         conflux recover --tag TAG --only homebrew --apply --tap-checkout DIR")
		if fs.Lookup("only") == nil {
			c.line("\n  Run conflux recover --only homebrew --help for tap repair flags.")
		}
	}
	c.line("\n  %s", c.paint(info, "Flags"))
	fs.VisitAll(func(f *flag.Flag) {
		arg, usage := flag.UnquoteUsage(f)
		name := strings.TrimSpace("--" + f.Name + " " + arg)
		if f.DefValue != "" && f.DefValue != "false" {
			usage += c.paint(dim, " (default "+label(f.DefValue)+")")
		}
		c.line("    %s %s", c.paint(bold, fmt.Sprintf("%-24s", name)), usage)
	})
	c.line("    %s Show help", c.paint(bold, fmt.Sprintf("%-24s", "-h, --help")))
	if c.err != nil {
		return c.err
	}
	return flag.ErrHelp
}
