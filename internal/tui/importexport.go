package tui

import (
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

// importInput drives the 'i' import-labels prompt: a single field accepting
// a local file path, an http(s) URL, or a git+ repository reference.
type importInput struct {
	input textinput.Model
}

func newImportInput() importInput {
	ti := textinput.New()
	ti.Placeholder = "path, URL, or git+<repo>//<path>[#ref]"
	ti.Focus()
	ti.CharLimit = 256
	ti.Width = 60
	ti.Prompt = stylePurple.Render("▸ Import labels from » ")
	return importInput{input: ti}
}

func (ii importInput) Update(msg tea.Msg) (importInput, tea.Cmd) {
	var cmd tea.Cmd
	ii.input, cmd = ii.input.Update(msg)
	return ii, cmd
}

func (ii importInput) View() string {
	return ii.input.View()
}

func (ii importInput) Value() string {
	return strings.TrimSpace(ii.input.Value())
}

// exportInput drives the 'e' export-labels prompt: a destination file path.
// Format is inferred from the extension (.toml → TOML, otherwise YAML).
type exportInput struct {
	input textinput.Model
}

func newExportInput() exportInput {
	ti := textinput.New()
	ti.Placeholder = "output file path (.yaml or .toml)"
	ti.Focus()
	ti.CharLimit = 256
	ti.Width = 60
	ti.Prompt = stylePurple.Render("▸ Export labels to » ")
	return exportInput{input: ti}
}

func (ei exportInput) Update(msg tea.Msg) (exportInput, tea.Cmd) {
	var cmd tea.Cmd
	ei.input, cmd = ei.input.Update(msg)
	return ei, cmd
}

func (ei exportInput) View() string {
	return ei.input.View()
}

func (ei exportInput) Value() string {
	return strings.TrimSpace(ei.input.Value())
}
