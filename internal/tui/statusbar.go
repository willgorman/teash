package tui

import (
	"fmt"
	"time"

	"github.com/willgorman/teash/internal/tmux"
)

func (m Model) renderStatusBar() string {
	cluster := m.service.ActiveCluster()
	clusterStr := styleCluster.Render(cluster)

	cacheAge := ""
	if updated, err := m.service.CacheLastUpdated(); err == nil && !updated.IsZero() {
		age := time.Since(updated).Truncate(time.Second)
		cacheAge = fmt.Sprintf(" | cache: %s ago", formatDuration(age))
	}

	status := ""
	if m.refreshing {
		status = " | Refreshing..."
	} else if m.status != "" {
		status = " | " + m.status
	}

	errStr := ""
	if m.err != nil {
		errStr = " | " + styleError.Render(m.err.Error())
	}

	count := fmt.Sprintf(" | %d servers", len(m.servers))

	selStr := ""
	if n := len(m.selectedHosts); n > 0 {
		selStr = fmt.Sprintf(" | selected: %d/%d", n, tmux.MaxPanes)
	}

	modeStr := ""
	switch m.mode {
	case ModeSearch:
		modeStr = " | MODE: search"
	case ModeAddLabel:
		modeStr = " | MODE: add label"
	case ModeColumnFilter, ModeColumnFilterValue:
		modeStr = " | MODE: column filter"
	}

	helpText := " | j/k:nav enter:ssh r:refresh a:label /:search c:filter shift+←/→:scroll cols q:quit"
	if m.tmuxAvailable {
		helpText = " | j/k:nav enter:ssh space:select(tmux) r:refresh a:label /:search c:filter shift+←/→:scroll cols q:quit"
	}
	help := styleHelp.Render(helpText)

	return styleStatusBar.Render(clusterStr + count + selStr + cacheAge + status + modeStr + errStr + help)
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
