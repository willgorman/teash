package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/willgorman/teash/internal/app"
)

// saveFilterSetInput drives the 's' save-current-filter form: a name field
// plus a global/cluster scope toggle (tab).
type saveFilterSetInput struct {
	input  textinput.Model
	global bool
}

func newSaveFilterSetInput() saveFilterSetInput {
	ti := textinput.New()
	ti.Placeholder = "name..."
	ti.Focus()
	ti.CharLimit = 64
	ti.Width = 40
	return saveFilterSetInput{input: ti}
}

func (si saveFilterSetInput) Update(msg tea.Msg) (saveFilterSetInput, tea.Cmd) {
	var cmd tea.Cmd
	si.input, cmd = si.input.Update(msg)
	return si, cmd
}

func (si saveFilterSetInput) Name() string {
	return strings.TrimSpace(si.input.Value())
}

func (si saveFilterSetInput) View() string {
	scope := "cluster"
	if si.global {
		scope = "global"
	}
	prompt := stylePurple.Render(fmt.Sprintf("▸ Save filter as [%s] (tab: toggle scope, enter: save, esc: cancel) » ", scope))
	return prompt + si.input.View()
}

// filterSetListView renders the saved-filter-set browser ('f' mode): apply
// the highlighted entry with enter, delete it with 'x'.
func filterSetListView(items []app.FilterSetItem, cursor int) string {
	var sb strings.Builder
	sb.WriteString(styleCluster.Render("▸ Filter sets (enter: apply, x: delete, esc: close):") + "\n")
	if len(items) == 0 {
		sb.WriteString(styleHelp.Render("  (none saved — press 's' from an active filter to save one)") + "\n")
		return sb.String()
	}
	for i, item := range items {
		marker := "  "
		nameStr := item.Name
		if i == cursor {
			marker = styleCluster.Render("▸ ")
			nameStr = styleCluster.Render(item.Name)
		}
		scope := "cluster"
		if item.Global {
			scope = "global"
		}
		fmt.Fprintf(&sb, "%s%s  %s  %s\n", marker, nameStr, styleHelp.Render("["+scope+"]"), styleSuccess.Render(filterSetSummary(item)))
	}
	return sb.String()
}

// filterSetSummary renders a compact human-readable description of a saved
// filter set's contents (whichever filter kind it captured).
func filterSetSummary(item app.FilterSetItem) string {
	if item.Search != "" {
		return fmt.Sprintf("search:%q", item.Search)
	}
	parts := make([]string, 0, len(item.ColumnFilters))
	for _, cf := range item.ColumnFilters {
		parts = append(parts, fmt.Sprintf("%s=%s", cf.Column, strings.Join(cf.Values, ",")))
	}
	return strings.Join(parts, " AND ")
}
