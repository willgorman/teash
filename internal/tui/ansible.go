package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/willgorman/teash/internal/ansible"
)

// ansibleImportInput drives the 'I' import-ansible-inventory prompt: a
// single field accepting a local file, a local directory, or a git+
// repository reference.
type ansibleImportInput struct {
	input textinput.Model
}

func newAnsibleImportInput() ansibleImportInput {
	ti := textinput.New()
	ti.Placeholder = "inventory path, dir, or git+<repo>//<dir>[#ref]"
	ti.Focus()
	ti.CharLimit = 256
	ti.Width = 60
	ti.Prompt = stylePurple.Render("▸ Import ansible inventory from » ")
	return ansibleImportInput{input: ti}
}

func (ai ansibleImportInput) Update(msg tea.Msg) (ansibleImportInput, tea.Cmd) {
	var cmd tea.Cmd
	ai.input, cmd = ai.input.Update(msg)
	return ai, cmd
}

func (ai ansibleImportInput) View() string {
	return ai.input.View()
}

func (ai ansibleImportInput) Value() string {
	return strings.TrimSpace(ai.input.Value())
}

// importSummaryView renders the reconciliation report left on screen after
// an ansible import. Unmatched host lists are capped so a big inventory
// can't push the table off the terminal, and the whole block is trimmed to
// half the terminal height as a backstop.
func importSummaryView(r ansible.Report, height int) string {
	var sb strings.Builder
	sb.WriteString(styleCluster.Render("▸ Ansible import (esc: dismiss):") + "\n")

	lines := strings.Split(strings.TrimRight(r.Detail(8), "\n"), "\n")
	maxLines := max(height/2, 6)
	hidden := 0
	if len(lines) > maxLines {
		hidden = len(lines) - maxLines
		lines = lines[:maxLines]
	}

	for _, line := range lines {
		switch {
		case strings.HasPrefix(line, "WARNING"), strings.HasPrefix(line, "DRY RUN"),
			strings.HasPrefix(line, "   "):
			sb.WriteString(styleWarning.Render(line) + "\n")
		case strings.HasPrefix(line, "  "):
			sb.WriteString(styleHelp.Render(line) + "\n")
		default:
			sb.WriteString(line + "\n")
		}
	}
	if hidden > 0 {
		sb.WriteString(styleHelp.Render(fmt.Sprintf("  (+%d more lines)", hidden)) + "\n")
	}

	return sb.String()
}
