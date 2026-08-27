package tui

import "github.com/charmbracelet/lipgloss"

var (
	styleTitle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("205"))

	styleStatusBar = lipgloss.NewStyle().
			Foreground(lipgloss.Color("240"))

	styleError = lipgloss.NewStyle().
			Foreground(lipgloss.Color("196")).
			Bold(true)

	styleHelp = lipgloss.NewStyle().
			Foreground(lipgloss.Color("241"))

	styleCluster = lipgloss.NewStyle().
			Foreground(lipgloss.Color("39")).
			Bold(true)

	stylePrompt = lipgloss.NewStyle().
			Foreground(lipgloss.Color("205"))

	// styleHighlightRow matches bubble-table's default cursor-row background
	// so replacing its built-in highlighting via WithRowStyleFunc doesn't
	// change how the cursor row looks.
	styleHighlightRow = lipgloss.NewStyle().
				Background(lipgloss.Color("#334"))

	// styleSelectedRow marks a row checked off for multi-host tmux connect.
	styleSelectedRow = lipgloss.NewStyle().
				Background(lipgloss.Color("23")).
				Foreground(lipgloss.Color("255"))
)
