package tui

import "github.com/charmbracelet/lipgloss"

// Neon cyberpunk palette. Kept as named colors so every element in the UI
// draws from the same small set instead of scattering ad-hoc hex values.
var (
	colorCyan    = lipgloss.Color("#2DE2E6") // borders, primary accents
	colorMagenta = lipgloss.Color("#F72585") // titles, prompts, active mode
	colorPurple  = lipgloss.Color("#7B2FF7") // secondary accent
	colorGreen   = lipgloss.Color("#00FFAB") // success / selection
	colorYellow  = lipgloss.Color("#FFD60A") // in-progress / warnings
	colorRed     = lipgloss.Color("#FF1053") // errors
	colorMuted   = lipgloss.Color("#8A7CA8") // secondary/help text
	colorDim     = lipgloss.Color("#5C4F72") // separators, faint chrome

	colorMint = lipgloss.Color("#7CFFCB") // cursor sitting on a checked-off row

	// colorInk is the text color used on top of the bright row-highlight
	// backgrounds below. Those backgrounds are intentionally high-luminance
	// so the cursor/selection reads clearly against dark shell themes
	// (a dark-on-dark tint blends into the terminal's own background);
	// colorInk keeps the text legible against that brightness.
	colorInk = lipgloss.Color("#0A0014")
)

var (
	styleTitle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorMagenta)

	styleTitleAccent = lipgloss.NewStyle().
				Foreground(colorCyan)

	styleDivider = lipgloss.NewStyle().
			Foreground(colorDim)

	styleStatusBar = lipgloss.NewStyle().
			Foreground(colorMuted)

	styleSeparator = lipgloss.NewStyle().
			Foreground(colorDim)

	styleError = lipgloss.NewStyle().
			Foreground(colorRed).
			Bold(true)

	styleWarning = lipgloss.NewStyle().
			Foreground(colorYellow)

	styleHelp = lipgloss.NewStyle().
			Foreground(colorDim)

	styleCluster = lipgloss.NewStyle().
			Foreground(colorCyan).
			Bold(true)

	styleSuccess = lipgloss.NewStyle().
			Foreground(colorGreen).
			Bold(true)

	stylePrompt = lipgloss.NewStyle().
			Foreground(colorMagenta).
			Bold(true)

	stylePurple = lipgloss.NewStyle().
			Foreground(colorPurple).
			Bold(true)

	styleSpinner = lipgloss.NewStyle().
			Foreground(colorCyan)

	// styleHighlightRow marks the cursor row with a solid neon bar, high
	// enough in luminance to read clearly against dark shell themes.
	styleHighlightRow = lipgloss.NewStyle().
				Background(colorCyan).
				Foreground(colorInk).
				Bold(true)

	// styleSelectedRow marks a row checked off for multi-host tmux connect.
	styleSelectedRow = lipgloss.NewStyle().
				Background(colorGreen).
				Foreground(colorInk).
				Bold(true)

	// styleSelectedHighlightRow is the cursor sitting on a checked-off row.
	styleSelectedHighlightRow = lipgloss.NewStyle().
					Background(colorMint).
					Foreground(colorInk).
					Bold(true)

	// styleHeader colors the table's column headers.
	styleHeader = lipgloss.NewStyle().
			Foreground(colorMagenta).
			Bold(true)

	// styleTableBorder colors every border glyph the table draws (outer
	// frame, header rule, column dividers, footer rule). BorderForeground
	// is what actually colors border glyphs in lipgloss; Foreground here
	// only affects cell text, but is set too since row/header styles
	// Inherit this as their base.
	styleTableBorder = lipgloss.NewStyle().
				Foreground(colorCyan).
				BorderForeground(colorCyan)
)
