// Package tui presents the same release snapshots as the command line.
package tui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/ch55secake/conflux/internal/observe"
	"github.com/charmbracelet/x/ansi"
)

type project struct {
	path, name string
	config     observe.Config
	snap       observe.Snapshot
	report     observe.Report
	loading    bool
}
type loaded struct {
	index   int
	project project
}
type model struct {
	ctx                     context.Context
	projects                []project
	selected, width, height int
}

func Run(paths string) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m := &model{ctx: ctx, width: 80, height: 24}
	if paths == "" {
		paths = "."
	}
	for _, p := range filepath.SplitList(paths) {
		if filepath.Ext(p) != ".toml" {
			p = filepath.Join(p, "conflux.toml")
		}
		m.projects = append(m.projects, project{path: p, name: p, loading: true})
	}
	_, e := tea.NewProgram(m, tea.WithInput(os.Stdin), tea.WithOutput(os.Stdout)).Run()
	return e
}
func load(ctx context.Context, path string) project {
	p := project{path: path, name: path}
	f, e := os.Open(path)
	if e == nil {
		p.config, e = observe.Load(f)
		_ = f.Close()
	}
	if e != nil {
		p.snap.Problem = e.Error()
	} else {
		p.name = p.config.Repository
		ctx, cancel := context.WithTimeout(ctx, time.Minute)
		defer cancel()
		p.snap = observe.GitHub(ctx).Observe(p.config, "")
	}
	p.report = p.config.Evaluate(p.snap)
	return p
}
func (m *model) Init() tea.Cmd {
	var cmds []tea.Cmd
	for i, p := range m.projects {
		m.projects[i].loading = true
		cmds = append(cmds, func() tea.Msg { return loaded{i, load(m.ctx, p.path)} })
	}
	return tea.Batch(cmds...)
}
func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch v := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = v.Width
		m.height = v.Height
	case loaded:
		m.projects[v.index] = v.project
	case tea.KeyPressMsg:
		switch v.String() {
		case "ctrl+c", "q":
			return m, tea.Quit
		case "up", "k":
			m.selected = max(0, m.selected-1)
		case "down", "j":
			m.selected = min(len(m.projects)-1, m.selected+1)
		case "r":
			for _, p := range m.projects {
				if p.loading {
					return m, nil
				}
			}
			return m, m.Init()
		}
	}
	return m, nil
}

var (
	brand    = lipgloss.NewStyle().Foreground(lipgloss.Color("#82E9F0")).Bold(true)
	muted    = lipgloss.NewStyle().Foreground(lipgloss.Color("#A1AAC4"))
	selected = lipgloss.NewStyle().Background(lipgloss.Color("#343C57")).Foreground(lipgloss.Color("#F1F2F6"))
	accent   = lipgloss.NewStyle().Foreground(lipgloss.Color("#C9A7FF"))
)

func clean(s string) string { return strings.Join(strings.Fields(ansi.Strip(s)), " ") }
func (p project) summary() string {
	if p.loading {
		return "Refreshing…"
	}
	return fmt.Sprintf("GitHub     %s %s\nHomebrew   %s %s\n%s", p.snap.Tag, p.report.Publication, p.snap.Tap.Tag, p.report.Distribution, clean(p.report.Reason))
}
func (m *model) View() tea.View {
	w, h := max(1, m.width), max(1, m.height)
	height := max(1, h-4)
	wide := w >= 86
	left := w
	if wide {
		left = min(42, w/3)
	}
	rows := []string{}
	start := max(0, m.selected-height+1)
	for i := start; i < min(len(m.projects), start+height); i++ {
		p := m.projects[i]
		label := "  " + clean(p.name)
		if i == m.selected {
			label = selected.Width(left).Render(ansi.Truncate("› "+clean(p.name), left, "…"))
		}
		rows = append(rows, ansi.Truncate(label, left, "…"))
	}
	p := m.projects[m.selected]
	detail := accent.Render(clean(p.name)) + "\n\n" + p.summary()
	body := detail
	if wide {
		body = lipgloss.JoinHorizontal(lipgloss.Top, lipgloss.NewStyle().Width(left).Render(strings.Join(rows, "\n")), "   ", lipgloss.NewStyle().Width(w-left-3).Render(detail))
	}
	header := brand.Render(" CONFLUX") + "  " + muted.Render(fmt.Sprintf("Releases   %d / %d", m.selected+1, len(m.projects)))
	footer := muted.Render(" ↑↓ / jk select   r refresh   q quit")
	frame := ansi.Truncate(header, w, "") + "\n\n" + lipgloss.NewStyle().Width(w).Height(height).MaxHeight(height).Render(body) + "\n\n" + ansi.Truncate(footer, w, "")
	view := tea.NewView(lipgloss.NewStyle().MaxHeight(h).MaxWidth(w).Render(frame))
	view.AltScreen = true
	return view
}
