package tui

import (
	"charm.land/lipgloss/v2"
	"fmt"
	"github.com/charmbracelet/x/ansi"
	"maps"
	"slices"
	"strings"
	"time"
)

var tabs = []string{"Overview", "Stages", "Assets", "History", "Diagnostics"}

func (p project) marker() string {
	color := "#9AE8B8"
	switch {
	case p.loading:
		return muted.Render("◌")
	case p.snap.Stale || p.report.Action == "blocked":
		color = "#FF959A"
	case p.report.Distribution == "pending_distribution":
		color = "#FBD389"
	case p.report.Distribution == "superseded":
		color = "#A1AAC4"
	}
	return lipgloss.NewStyle().Foreground(lipgloss.Color(color)).Render("●")
}
func stamp(at time.Time) string {
	if at.IsZero() {
		return "unknown"
	}
	return at.UTC().Format("02 Jan 2006 15:04:05 UTC")
}
func (p project) lines(tab int) []string {
	if p.loading {
		return []string{"Refreshing…"}
	}
	s, r := p.snap, p.report
	var rows []string
	add := func(format string, args ...any) { rows = append(rows, fmt.Sprintf(format, args...)) }
	switch tab {
	case 0:
		add("GitHub     %s  %s", s.Tag, r.Publication)
		add("Homebrew   %s  %s", s.Tap.Tag, r.Distribution)
		if s.PR != 0 {
			add("Proposal   #%d → %s", s.PR, s.Proposal.Tag)
		}
		add("Integrity  %s · %d assets", r.Integrity, len(s.Assets))
		add("Published  %s", stamp(s.PublishedAt))
		add("Observed   %s", stamp(s.Observed))
		if r.Distribution == "pending_distribution" && !s.PublishedAt.IsZero() {
			add("Pending    %s", s.Observed.Sub(s.PublishedAt).Round(time.Second))
		}
		add("Next       %s", r.Action)
		if r.Reason != "" {
			add("%s", clean(r.Reason))
		}
	case 1:
		tag := s.Tag
		if len(p.history) > 0 {
			tag = p.history[0].Tag
		}
		add("Pipeline  %s", tag)
		for _, stage := range []string{"prepare", "build", "package", "verify", "publish", "homebrew"} {
			state := "unobserved"
			if stage == "publish" && tag == s.Tag {
				state = r.Publication
			}
			if stage == "homebrew" && tag == s.Tag {
				state = r.Distribution
			}
			for _, ev := range p.history {
				if ev.Stage == stage && ev.Tag == tag {
					state = fmt.Sprintf("%s  %s  %s", ev.State, ev.Duration, stamp(ev.At))
					break
				}
			}
			add("%-10s %s", stage, state)
		}
	case 2:
		for _, name := range slices.Sorted(maps.Keys(s.Assets)) {
			add("%s", clean(name))
			add("sha256:%s", clean(s.Assets[name]))
		}
		for _, n := range slices.Sorted(maps.Keys(s.Resources)) {
			add("Resource %s  %s", n, s.Resources[n])
		}
	case 3:
		for _, ev := range p.history {
			add("%s  %s  %s", stamp(ev.At), ev.Tag, ev.Channel)
			add("  %s · %s · %s", ev.Stage, ev.State, ev.Duration)
		}
	case 4:
		add("Source  %s", s.Commit)
		add("Tap     %s", s.TapCommit)
		if r.Reason != "" {
			add("%s", r.Reason)
		}
		if p.diagnostic != "" {
			add("%s", p.diagnostic)
		}
		for _, ev := range p.history {
			if ev.State == "failed" {
				add("%s  %s  %s: %s", stamp(ev.At), ev.Tag, ev.Stage, ev.Detail)
			}
		}
	}
	if len(rows) == 0 {
		return []string{"No records available."}
	}
	return rows
}
func (m *model) detail(p project, w, h int) string {
	labels := slices.Clone(tabs)
	labels[m.tab] = brand.Render(labels[m.tab])
	nav := strings.Join(labels, "  ")
	if lipgloss.Width(nav) > w {
		nav = fmt.Sprintf("‹ %s  %d/%d ›", labels[m.tab], m.tab+1, len(tabs))
	}
	head := ansi.Truncate(p.marker()+" "+accent.Render(clean(p.name)), w, "…") + "\n" + ansi.Truncate(nav, w, "…") + "\n\n"
	var lines []string
	for _, line := range p.lines(m.tab) {
		lines = append(lines, strings.Split(ansi.Hardwrap(ansi.Strip(line), w, true), "\n")...)
	}
	visible := max(1, h-3)
	first := min(m.offset, max(0, len(lines)-visible))
	return head + strings.Join(lines[first:min(len(lines), first+visible)], "\n")
}
