package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/evertras/bubble-table/table"

	"github.com/willgorman/teash/internal/app"
)

const (
	colHostname = app.ColHostname
	colIP       = app.ColIP
	colOS       = app.ColOS

	hostnameWidth = 30
	ipWidth       = 16
	osWidth       = 28

	minLabelWidth = 10
)

// buildColumns lays out Hostname/IP/OS as fixed-width identity columns and
// gives each label its own flex column so they share whatever width is left
// proportionally, instead of a manually divided fixed width. Before the
// first WindowSizeMsg (width <= 0) flex columns have no target width to
// stretch to, so labels fall back to a fixed minimum width.
func buildColumns(labelKeys []string, width int) []table.Column {
	cols := []table.Column{
		table.NewColumn(colHostname, "HOSTNAME", hostnameWidth).WithFiltered(true),
		table.NewColumn(colIP, "IP", ipWidth).WithFiltered(true),
		table.NewColumn(colOS, "OS", osWidth).WithFiltered(true),
	}

	for _, key := range labelKeys {
		title := strings.ToUpper(key)
		if width <= 0 {
			cols = append(cols, table.NewColumn(key, title, minLabelWidth).WithFiltered(true))
			continue
		}
		cols = append(cols, table.NewFlexColumn(key, title, 1).WithFiltered(true))
	}

	return cols
}

func buildRows(servers []app.ServerView, labelKeys []string) []table.Row {
	rows := make([]table.Row, len(servers))
	for i, sv := range servers {
		data := table.RowData{
			colHostname: sv.Hostname,
			colIP:       sv.Addr,
			colOS:       sv.OS,
		}
		for _, key := range labelKeys {
			data[key] = sv.AllLabels[key]
		}
		rows[i] = table.NewRow(data)
	}
	return rows
}

// buildTable constructs the table model. selectedHosts supplies which
// hostnames are currently checked off for multi-host tmux connect; those
// rows are rendered with a distinct background instead of a checkbox column
// so the table doesn't lose horizontal space to a selection indicator.
func buildTable(servers []app.ServerView, labelKeys []string, width, height int, selectedHosts map[string]bool) table.Model {
	cols := buildColumns(labelKeys, width)
	rows := buildRows(servers, labelKeys)

	// The table chrome (top/bottom borders, header separator, footer
	// separator + pagination footer) always adds 6 lines on top of the
	// visible data rows, and the title banner above the table plus the
	// status bar below it take 1 line each. Under-reserving here causes
	// the rendered output to exceed the terminal height, which pushes the
	// header off-screen via terminal scrollback instead of the table's own
	// (header-preserving) pagination.
	const tableChromeLines = 6
	const titleLines = 1
	const statusBarLines = 1
	tableHeight := max(height-tableChromeLines-titleLines-statusBarLines, 3)

	t := table.New(cols).
		WithRows(rows).
		WithPageSize(tableHeight).
		Focused(true).
		SortByAsc(colHostname).
		Border(borderNeon).
		WithBaseStyle(lipgloss.NewStyle().Align(lipgloss.Left).Inherit(styleTableBorder)).
		HeaderStyle(styleHeader).
		WithRowStyleFunc(func(in table.RowStyleFuncInput) lipgloss.Style {
			hostname, _ := in.Row.Data[colHostname].(string)
			selected := selectedHosts[hostname]

			switch {
			case in.IsHighlighted && selected:
				return styleSelectedHighlightRow
			case in.IsHighlighted:
				return styleHighlightRow
			case selected:
				return styleSelectedRow
			default:
				return lipgloss.NewStyle()
			}
		})

	if width > 0 {
		if len(labelKeys) > 0 {
			t = t.WithTargetWidth(targetTableWidth(len(labelKeys), len(cols), width))
		}
		t = t.WithMaxTotalWidth(width).
			WithHorizontalFreezeColumnCount(3)
	}

	return t
}

// targetTableWidth is the width flex label columns are told to stretch to
// fill. Flex columns have no minimum of their own, so this floors the target
// at a size that guarantees each label gets at least minLabelWidth, rather
// than letting them get squeezed to unreadable slivers on a narrow terminal.
// WithMaxTotalWidth (the real terminal width, applied separately) then kicks
// in horizontal scrolling for whatever doesn't fit past that floor, the same
// as it would for oversized fixed-width columns.
func targetTableWidth(numLabelCols, numCols, width int) int {
	borderOverhead := numCols + 1
	floor := hostnameWidth + ipWidth + osWidth + numLabelCols*minLabelWidth + borderOverhead
	return max(width, floor)
}

// borderNeon draws a heavy outer frame (and header rule) around a fine
// single-line inner grid — a solid "card" containing a delicate data grid,
// rather than a uniformly heavy or uniformly thin box. The junctions where
// the heavy frame meets the thin column dividers use mixed-weight glyphs
// (┯ ┷ ┿); those are part of the standard box-drawing block and render fine
// on modern coding fonts (SF Mono, Menlo, JetBrains Mono, etc).
var borderNeon = table.Border{
	Top:    "━",
	Left:   "┃",
	Right:  "┃",
	Bottom: "━",

	TopLeft:     "┏",
	TopRight:    "┓",
	BottomLeft:  "┗",
	BottomRight: "┛",

	TopJunction:    "┯",
	LeftJunction:   "┣",
	RightJunction:  "┫",
	BottomJunction: "┷",
	InnerJunction:  "┿",

	InnerDivider: "│",
}
