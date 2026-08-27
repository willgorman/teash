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

	minLabelWidth = 10
)

func buildColumns(labelKeys []string, width int) []table.Column {
	// Calculate widths
	hostnameW := 30
	ipW := 16
	osW := 28

	cols := []table.Column{
		table.NewColumn(colHostname, "HOSTNAME", hostnameW).WithFiltered(true),
		table.NewColumn(colIP, "IP", ipW).WithFiltered(true),
		table.NewColumn(colOS, "OS", osW).WithFiltered(true),
	}

	labelW := minLabelWidth
	if len(labelKeys) > 0 && width > 0 {
		remaining := width - hostnameW - ipW - osW - 4 // borders/padding
		perCol := remaining / len(labelKeys)
		labelW = max(perCol, minLabelWidth)
	}

	for _, key := range labelKeys {
		cols = append(cols, table.NewColumn(key, strings.ToUpper(key), labelW).WithFiltered(true))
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
		BorderRounded().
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
		t = t.WithMaxTotalWidth(width).
			WithHorizontalFreezeColumnCount(3)
	}

	return t
}
