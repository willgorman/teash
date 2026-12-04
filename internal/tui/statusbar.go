package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"

	"github.com/willgorman/teash/internal/multiplexer"
)

// renderTitle draws the slim neon banner above the table.
func (m Model) renderTitle() string {
	brand := styleTitle.Render("⚡ TEASH") + styleTitleAccent.Render(" //") + " " + styleCluster.Render(m.service.ActiveCluster())

	width := m.width
	if width <= 0 {
		width = lipgloss.Width(brand)
	}
	rule := ""
	if pad := width - lipgloss.Width(brand) - 1; pad > 0 {
		rule = " " + styleDivider.Render(strings.Repeat("─", pad))
	}
	return brand + rule
}

// segment renders a single status bar chip: an icon plus styled text.
func segment(icon string, style func(...string) string, text string) string {
	if text == "" {
		return ""
	}
	return style(icon + " " + text)
}

func (m Model) renderStatusBar() string {
	segments := make([]string, 0, 8)

	segments = append(segments, segment("⬡", styleCluster.Render, m.service.ActiveCluster()))
	segments = append(segments, segment("▤", styleStatusBar.Render, fmt.Sprintf("%d servers", len(m.servers))))

	if n := len(m.selectedHosts); n > 0 {
		segments = append(segments, segment("◉", styleSuccess.Render, fmt.Sprintf("%d/%d selected", n, multiplexer.MaxPanes)))
	}

	if updated, err := m.service.CacheLastUpdated(); err == nil && !updated.IsZero() {
		age := time.Since(updated).Truncate(time.Second)
		segments = append(segments, segment("⟳", styleHelp.Render, fmt.Sprintf("cache %s ago", formatDuration(age))))
	}

	if m.refreshing {
		segments = append(segments, m.spinner.View()+" "+styleWarning.Render("refreshing"))
	} else if m.status != "" {
		segments = append(segments, segment("ℹ", styleWarning.Render, m.status))
	}

	switch m.mode {
	case ModeSearch:
		segments = append(segments, segment("●", stylePrompt.Render, "MODE: search"))
	case ModeAddLabel:
		segments = append(segments, segment("●", stylePurple.Render, "MODE: add label"))
	case ModeDeleteLabel:
		segments = append(segments, segment("●", stylePurple.Render, "MODE: delete label"))
	case ModeColumnFilter, ModeColumnFilterValue:
		segments = append(segments, segment("●", styleCluster.Render, "MODE: column filter"))
	case ModeSaveFilterSet:
		segments = append(segments, segment("●", stylePurple.Render, "MODE: save filter set"))
	case ModeFilterSetList:
		segments = append(segments, segment("●", styleCluster.Render, "MODE: filter sets"))
	case ModeImportLabels:
		segments = append(segments, segment("●", stylePurple.Render, "MODE: import labels"))
	case ModeExportLabels:
		segments = append(segments, segment("●", stylePurple.Render, "MODE: export labels"))
	case ModeImportAnsible:
		segments = append(segments, segment("●", stylePurple.Render, "MODE: import ansible"))
	case ModeImportSummary:
		segments = append(segments, segment("●", styleCluster.Render, "MODE: import summary"))
	}

	if m.err != nil {
		segments = append(segments, segment("✖", styleError.Render, m.err.Error()))
	}

	helpText := "j/k:nav enter:ssh r:refresh a:label d:del label i:import I:ansible e:export /:search c:filter s:save filter f:filter sets shift+←/→:scroll cols q:quit"
	if m.multiplexer != "" {
		helpText = "j/k:nav enter:ssh space:select(" + m.multiplexer + ") r:refresh a:label d:del label i:import I:ansible e:export /:search c:filter s:save filter f:filter sets shift+←/→:scroll cols q:quit"
	}
	segments = append(segments, styleHelp.Render(helpText))

	return joinNonEmpty(segments, styleSeparator.Render(" │ "))
}

func joinNonEmpty(parts []string, sep string) string {
	var sb strings.Builder
	first := true
	for _, p := range parts {
		if p == "" {
			continue
		}
		if !first {
			sb.WriteString(sep)
		}
		sb.WriteString(p)
		first = false
	}
	return sb.String()
}

func formatDuration(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm", int(d.Minutes()))
	}
	return fmt.Sprintf("%dh%dm", int(d.Hours()), int(d.Minutes())%60)
}
