package tui

import (
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/ch55secake/conflux/internal/ledger"
	"github.com/ch55secake/conflux/internal/observe"
	"github.com/charmbracelet/x/ansi"
	"strings"
	"testing"
)

func TestInspect(t *testing.T) {
	p := project{name: "a/b", snap: observe.Snapshot{Tag: "v1.0.1", Assets: map[string]string{"app.zip": strings.Repeat("a", 64)}}, report: observe.Report{Distribution: "pending_distribution", Reason: "stale"}, history: []ledger.Entry{{Tag: "v1.0.1", Event: ledger.Event{Stage: "verify", State: "failed", Detail: "bad checksum"}}}}
	m := &model{projects: []project{{name: "first"}, p}}
	m.Update(tea.KeyPressMsg{Code: 'j', Text: "j"})
	for i, want := range []string{"pending_distribution", "verify", "app.zip", "failed", "bad checksum"} {
		for _, width := range []int{42, 120} {
			m.Update(tea.WindowSizeMsg{Width: width, Height: 24})
			view := m.View()
			text := ansi.Strip(view.Content)
			if !strings.Contains(text, want) || lipgloss.Width(text) > width || lipgloss.Height(text) > 24 || !view.AltScreen {
				t.Fatalf("tab %d: %s", i, text)
			}
		}
		m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	}
}
