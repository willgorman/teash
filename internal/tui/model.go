package tui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/evertras/bubble-table/table"

	"github.com/willgorman/teash/internal/ansible"
	"github.com/willgorman/teash/internal/app"
	"github.com/willgorman/teash/internal/labels"
	"github.com/willgorman/teash/internal/multiplexer"
)

// Mode represents the current TUI interaction mode.
type Mode int

const (
	ModeNormal Mode = iota
	ModeSearch
	ModeAddLabel
	ModeColumnFilter
	ModeColumnFilterValue
	ModeSaveFilterSet
	ModeFilterSetList
	ModeImportLabels
	ModeExportLabels
	ModeImportAnsible
	ModeImportSummary
	ModeDeleteLabel
)

// Model is the top-level BubbleTea model for the TUI.
type Model struct {
	service       *app.Service
	table         table.Model
	servers       []app.ServerView
	labelKeys     []string
	mode          Mode
	width         int
	height        int
	err           error
	status        string
	ready         bool
	refreshing    bool
	labelInput    labelInput
	labelDeleter  labelDeleter
	needLogin     bool
	searchInput   searchInput
	colSelector   columnSelector
	columnFilters []app.ColumnFilter // AND'd across columns, OR'd within a column
	activeSearch  string             // active '/' free-text query; mutually exclusive with columnFilters
	selectedHosts map[string]bool    // hostnames checked off for multi-host connect
	multiplexer   string             // multiplexer ("tmux"/"rex") used for multi-connect; "" if unavailable
	spinner       spinner.Model

	filterSetInput  saveFilterSetInput
	filterSetItems  []app.FilterSetItem
	filterSetCursor int
	lastFilterSet   *app.FilterSetItem // filter set most recently applied or saved; see activeFilterSetName

	importInput importInput
	exportInput exportInput

	ansibleInput ansibleImportInput
	importReport *ansible.Report // reconciliation report shown after an ansible import
}

// New creates a new TUI Model backed by the given service.
func New(service *app.Service) Model {
	sp := spinner.New()
	sp.Spinner = spinner.Points
	sp.Style = styleSpinner
	return Model{
		service:       service,
		mode:          ModeNormal,
		selectedHosts: map[string]bool{},
		multiplexer:   service.Multiplexer(),
		spinner:       sp,
	}
}

// rebuildTable rebuilds the table from current model state (visible
// servers, selection, dimensions), preserving the currently highlighted
// host if it's still visible. Call after anything that changes what should
// be displayed.
func (m Model) rebuildTable() table.Model {
	t := buildTable(m.visibleServers(), m.labelKeys, m.width, m.height, m.selectedHosts)
	if sv := m.SelectedServer(); sv != nil {
		for i, row := range t.GetVisibleRows() {
			if hostname, _ := row.Data[colHostname].(string); hostname == sv.Hostname {
				t = t.WithHighlightedRow(i)
				break
			}
		}
	}
	return t
}

type serversLoadedMsg struct {
	servers   []app.ServerView
	labelKeys []string
}

type errMsg struct{ err error }

type statusMsg struct{ text string }

type loginDoneMsg struct{}

func (m Model) Init() tea.Cmd {
	if !m.service.IsLoggedIn() && m.service.ActiveCluster() != "" {
		m.needLogin = true
		cmd := m.service.LoginCmd()
		return tea.ExecProcess(cmd, func(err error) tea.Msg {
			return loginDoneMsg{}
		})
	}
	return tea.Batch(m.loadServersCmd(), m.spinner.Tick)
}

func (m Model) loadServersCmd() tea.Cmd {
	return func() tea.Msg {
		servers, err := m.service.LoadServers()
		if err != nil {
			return errMsg{err}
		}
		labelKeys := m.service.AllLabelKeys(servers)
		return serversLoadedMsg{servers: servers, labelKeys: labelKeys}
	}
}

type labelsImportedMsg struct{ err error }

func (m Model) importLabelsCmd(source string) tea.Cmd {
	return func() tea.Msg {
		data, err := labels.Import(source)
		if err != nil {
			return labelsImportedMsg{err: fmt.Errorf("import: %w", err)}
		}
		if err := m.service.ImportLabels(data); err != nil {
			return labelsImportedMsg{err: fmt.Errorf("import: %w", err)}
		}
		return labelsImportedMsg{}
	}
}

type ansibleImportedMsg struct {
	report ansible.Report
	err    error
}

// importAnsibleCmd loads an inventory and merges it into the current
// cluster's labels. The TUI always imports with the default options;
// -vars/-groups-key/-prefix are available from `teash import-ansible`.
func (m Model) importAnsibleCmd(source string) tea.Cmd {
	return func() tea.Msg {
		inv, err := ansible.Load(source, ansible.LoadOptions{})
		if err != nil {
			return ansibleImportedMsg{err: fmt.Errorf("import ansible: %w", err)}
		}
		report, err := m.service.ImportAnsibleInventory(inv, app.AnsibleImportOptions{})
		if err != nil {
			return ansibleImportedMsg{err: fmt.Errorf("import ansible: %w", err)}
		}
		return ansibleImportedMsg{report: report}
	}
}

type refreshDoneMsg struct{}

func (m Model) refreshServersCmd() tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		servers, err := m.service.RefreshServers(ctx)
		if err != nil {
			return errMsg{err}
		}
		labelKeys := m.service.AllLabelKeys(servers)
		return serversLoadedMsg{servers: servers, labelKeys: labelKeys}
	}
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		if m.ready {
			m.table = m.rebuildTable()
		}
		return m, nil

	case serversLoadedMsg:
		m.servers = msg.servers
		m.labelKeys = msg.labelKeys
		m.table = m.rebuildTable()
		m.ready = true
		m.err = nil
		m.refreshing = false
		m.status = m.filterStatus()
		return m, nil

	case errMsg:
		m.err = msg.err
		m.refreshing = false
		m.status = ""
		return m, nil

	case statusMsg:
		m.status = msg.text
		return m, nil

	case loginDoneMsg:
		// After login, re-detect cluster and load servers
		return m, tea.Batch(func() tea.Msg {
			if err := m.service.DetectCluster(context.Background()); err != nil {
				return errMsg{err}
			}
			servers, err := m.service.LoadServers()
			if err != nil {
				return errMsg{err}
			}
			labelKeys := m.service.AllLabelKeys(servers)
			return serversLoadedMsg{servers: servers, labelKeys: labelKeys}
		}, m.spinner.Tick)

	case spinner.TickMsg:
		if !m.refreshing && m.ready {
			return m, nil
		}
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case labelsImportedMsg:
		if msg.err != nil {
			m.err = msg.err
			m.status = ""
			return m, nil
		}
		m.err = nil
		m.status = "Labels imported"
		return m, m.loadServersCmd()

	case ansibleImportedMsg:
		if msg.err != nil {
			m.err = msg.err
			m.status = ""
			return m, nil
		}
		report := msg.report
		m.err = nil
		m.importReport = &report
		m.mode = ModeImportSummary
		m.status = report.Summary()
		// Reload so the new label columns appear behind the summary. Note
		// serversLoadedMsg overwrites m.status, which is why the summary
		// lives in the overlay rather than only in the status bar.
		return m, m.loadServersCmd()

	case labelAddedMsg:
		if err := m.service.SetLabel(msg.hostname, msg.key, msg.value); err != nil {
			m.err = err
			m.mode = ModeNormal
			return m, nil
		}
		m.mode = ModeNormal
		m.status = fmt.Sprintf("Added %s:%s to %s", msg.key, msg.value, msg.hostname)
		return m, m.loadServersCmd()

	case tea.KeyMsg:
		return m.handleKey(msg)
	}

	// Pass to active inputs based on mode
	switch m.mode {
	case ModeAddLabel:
		var cmd tea.Cmd
		m.labelInput, cmd = m.labelInput.Update(msg)
		return m, cmd
	case ModeSearch:
		var cmd tea.Cmd
		m.searchInput, cmd = m.searchInput.Update(msg)
		return m, cmd
	case ModeColumnFilterValue:
		var cmd tea.Cmd
		m.colSelector, cmd = m.colSelector.Update(msg)
		return m, cmd
	case ModeSaveFilterSet:
		var cmd tea.Cmd
		m.filterSetInput, cmd = m.filterSetInput.Update(msg)
		return m, cmd
	case ModeImportLabels:
		var cmd tea.Cmd
		m.importInput, cmd = m.importInput.Update(msg)
		return m, cmd
	case ModeExportLabels:
		var cmd tea.Cmd
		m.exportInput, cmd = m.exportInput.Update(msg)
		return m, cmd
	case ModeImportAnsible:
		var cmd tea.Cmd
		m.ansibleInput, cmd = m.ansibleInput.Update(msg)
		return m, cmd
	}

	var cmd tea.Cmd
	m.table, cmd = m.table.Update(msg)
	return m, cmd
}

func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	// Always allow ctrl+c
	if isKey(msg, "ctrl+c") {
		return m, tea.Quit
	}

	// Handle mode-specific keys
	switch m.mode {
	case ModeAddLabel:
		return m.handleAddLabelKey(msg)
	case ModeDeleteLabel:
		return m.handleDeleteLabelKey(msg)
	case ModeSearch:
		return m.handleSearchKey(msg)
	case ModeColumnFilter, ModeColumnFilterValue:
		return m.handleColumnFilterKey(msg)
	case ModeSaveFilterSet:
		return m.handleSaveFilterSetKey(msg)
	case ModeFilterSetList:
		return m.handleFilterSetListKey(msg)
	case ModeImportLabels:
		return m.handleImportLabelsKey(msg)
	case ModeExportLabels:
		return m.handleExportLabelsKey(msg)
	case ModeImportAnsible:
		return m.handleAnsibleImportKey(msg)
	case ModeImportSummary:
		return m.handleImportSummaryKey(msg)
	}

	switch {
	case isKey(msg, KeyQuit):
		return m, tea.Quit
	case isKey(msg, KeyDown):
		m.table, _ = m.table.Update(tea.KeyMsg{Type: tea.KeyDown})
		return m, nil
	case isKey(msg, KeyUp):
		m.table, _ = m.table.Update(tea.KeyMsg{Type: tea.KeyUp})
		return m, nil
	case isKey(msg, KeyEnter):
		return m.handleConnect()
	case isKey(msg, KeySelect):
		return m.toggleSelection()
	case isKey(msg, KeyRefresh):
		if m.refreshing {
			return m, nil
		}
		m.refreshing = true
		m.status = ""
		return m, tea.Batch(m.refreshServersCmd(), m.spinner.Tick)
	case isKey(msg, KeyAddLabel):
		sv := m.SelectedServer()
		if sv != nil {
			m.mode = ModeAddLabel
			m.labelInput = newLabelInput(sv.Hostname)
			return m, m.labelInput.input.Focus()
		}
		return m, nil
	case isKey(msg, KeyDeleteLabel):
		sv := m.SelectedServer()
		if sv == nil {
			return m, nil
		}
		if len(sv.UserLabels) == 0 {
			m.status = fmt.Sprintf("%s has no user-defined labels to delete", sv.Hostname)
			return m, nil
		}
		m.mode = ModeDeleteLabel
		m.labelDeleter = newLabelDeleter(sv.Hostname, sv.UserLabels)
		return m, nil
	case isKey(msg, KeySearch):
		m.columnFilters = nil
		m.mode = ModeSearch
		m.searchInput = newSearchInput()
		m.table = m.rebuildTable()
		return m, m.searchInput.input.Focus()
	case isKey(msg, KeyColFilter):
		m.activeSearch = ""
		allCols := append([]string{colHostname, colIP, colOS}, m.labelKeys...)
		m.colSelector = newColumnSelector(allCols)
		m.mode = ModeColumnFilter
		m.table = m.rebuildTable()
		return m, nil
	case isKey(msg, KeySaveFilter):
		if len(m.columnFilters) == 0 && m.activeSearch == "" {
			m.status = "no active filter to save"
			return m, nil
		}
		m.mode = ModeSaveFilterSet
		m.filterSetInput = newSaveFilterSetInput()
		return m, m.filterSetInput.input.Focus()
	case isKey(msg, KeyFilterSets):
		items, err := m.service.ListFilterSets()
		if err != nil {
			m.err = err
			return m, nil
		}
		m.filterSetItems = items
		m.filterSetCursor = 0
		m.mode = ModeFilterSetList
		return m, nil
	case isKey(msg, KeyImport):
		m.mode = ModeImportLabels
		m.importInput = newImportInput()
		return m, m.importInput.input.Focus()
	case isKey(msg, KeyImportAnsible):
		m.mode = ModeImportAnsible
		m.ansibleInput = newAnsibleImportInput()
		return m, m.ansibleInput.input.Focus()
	case isKey(msg, KeyExport):
		m.mode = ModeExportLabels
		m.exportInput = newExportInput()
		return m, m.exportInput.input.Focus()
	}

	// Pass other keys to table for built-in handling
	var cmd tea.Cmd
	m.table, cmd = m.table.Update(msg)
	return m, cmd
}

func (m Model) handleSearchKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case isKey(msg, KeyEscape):
		// Clear search and return to normal
		m.mode = ModeNormal
		m.activeSearch = ""
		m.table = m.rebuildTable()
		m.status = ""
		return m, nil
	case isKey(msg, KeyEnter):
		// Apply search
		m.mode = ModeNormal
		m.activeSearch = m.searchInput.Value()
		m.table = m.rebuildTable()
		m.status = m.filterStatus()
		return m, nil
	}

	var cmd tea.Cmd
	m.searchInput, cmd = m.searchInput.Update(msg)
	return m, cmd
}

func (m Model) handleColumnFilterKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.mode == ModeColumnFilter {
		// Level 1: choosing a column
		switch {
		case isKey(msg, KeyEscape):
			m.mode = ModeNormal
			return m, nil
		case isKey(msg, KeyDown, KeyDownArrow, KeyCtrlNext):
			if m.colSelector.selected < len(m.colSelector.columns)-1 {
				m.colSelector.selected++
			}
			return m, nil
		case isKey(msg, KeyUp, KeyUpArrow, KeyCtrlPrev):
			if m.colSelector.selected > 0 {
				m.colSelector.selected--
			}
			return m, nil
		case isKey(msg, KeyClearFilter):
			col := m.colSelector.SelectedColumn()
			m.columnFilters = removeColumnFilter(m.columnFilters, col)
			m.table = m.rebuildTable()
			m.status = m.filterStatus()
			return m, nil
		case isKey(msg, KeyEnter):
			col := m.colSelector.SelectedColumn()
			allValues := app.DistinctColumnValues(m.servers, col)
			m.colSelector = m.colSelector.enterValues(allValues)
			m.mode = ModeColumnFilterValue
			return m, m.colSelector.input.Focus()
		}
		return m, nil
	}

	// Level 2: value checklist for the chosen column
	switch {
	case isKey(msg, KeyEscape, KeyEnter):
		m.colSelector = m.colSelector.backToColumns()
		m.mode = ModeColumnFilter
		return m, nil
	case isKey(msg, KeyToggle):
		col := m.colSelector.SelectedColumn()
		val := m.colSelector.HighlightedValue()
		if val != "" {
			m.columnFilters = toggleColumnFilterValue(m.columnFilters, col, val)
			m.table = m.rebuildTable()
			m.status = m.filterStatus()
		}
		return m, nil
	case isKey(msg, KeyDownArrow, KeyCtrlNext):
		if m.colSelector.valueCursor < len(m.colSelector.values)-1 {
			m.colSelector.valueCursor++
		}
		return m, nil
	case isKey(msg, KeyUpArrow, KeyCtrlPrev):
		if m.colSelector.valueCursor > 0 {
			m.colSelector.valueCursor--
		}
		return m, nil
	}

	var cmd tea.Cmd
	m.colSelector, cmd = m.colSelector.Update(msg)
	return m, cmd
}

func (m Model) handleSaveFilterSetKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case isKey(msg, KeyEscape):
		m.mode = ModeNormal
		return m, nil
	case isKey(msg, KeyToggleScope):
		m.filterSetInput.global = !m.filterSetInput.global
		return m, nil
	case isKey(msg, KeyEnter):
		name := m.filterSetInput.Name()
		if name == "" {
			m.err = fmt.Errorf("filter set name cannot be empty")
			return m, nil
		}
		var err error
		if m.filterSetInput.global {
			err = m.service.SaveGlobalFilterSet(name, m.columnFilters, m.activeSearch)
		} else {
			err = m.service.SaveClusterFilterSet(name, m.columnFilters, m.activeSearch)
		}
		if err != nil {
			m.err = err
			return m, nil
		}
		m.err = nil
		m.mode = ModeNormal
		m.lastFilterSet = &app.FilterSetItem{Name: name, Global: m.filterSetInput.global, ColumnFilters: m.columnFilters, Search: m.activeSearch}
		m.status = fmt.Sprintf("Saved filter set %q", name)
		return m, nil
	}

	var cmd tea.Cmd
	m.filterSetInput, cmd = m.filterSetInput.Update(msg)
	return m, cmd
}

func (m Model) handleFilterSetListKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case isKey(msg, KeyEscape):
		m.mode = ModeNormal
		return m, nil
	case isKey(msg, KeyDown, KeyDownArrow, KeyCtrlNext):
		if m.filterSetCursor < len(m.filterSetItems)-1 {
			m.filterSetCursor++
		}
		return m, nil
	case isKey(msg, KeyUp, KeyUpArrow, KeyCtrlPrev):
		if m.filterSetCursor > 0 {
			m.filterSetCursor--
		}
		return m, nil
	case isKey(msg, KeyEnter):
		if m.filterSetCursor < 0 || m.filterSetCursor >= len(m.filterSetItems) {
			return m, nil
		}
		item := m.filterSetItems[m.filterSetCursor]
		m.columnFilters = item.ColumnFilters
		m.activeSearch = item.Search
		m.lastFilterSet = &item
		m.mode = ModeNormal
		m.table = m.rebuildTable()
		m.status = m.filterStatus()
		return m, nil
	case isKey(msg, KeyClearFilter):
		if m.filterSetCursor < 0 || m.filterSetCursor >= len(m.filterSetItems) {
			return m, nil
		}
		item := m.filterSetItems[m.filterSetCursor]
		if err := m.service.DeleteFilterSet(item.Name, item.Global); err != nil {
			m.err = err
			return m, nil
		}
		if m.lastFilterSet != nil && m.lastFilterSet.Name == item.Name && m.lastFilterSet.Global == item.Global {
			m.lastFilterSet = nil
		}
		items, err := m.service.ListFilterSets()
		if err != nil {
			m.err = err
			return m, nil
		}
		m.filterSetItems = items
		if m.filterSetCursor >= len(m.filterSetItems) {
			m.filterSetCursor = max(len(m.filterSetItems)-1, 0)
		}
		m.status = fmt.Sprintf("Deleted filter set %q", item.Name)
		return m, nil
	}
	return m, nil
}

// removeColumnFilter returns filters with the entry for col dropped, if any.
func removeColumnFilter(filters []app.ColumnFilter, col string) []app.ColumnFilter {
	result := make([]app.ColumnFilter, 0, len(filters))
	for _, f := range filters {
		if f.Column != col {
			result = append(result, f)
		}
	}
	return result
}

// toggleColumnFilterValue adds val to col's OR set if absent, or removes it
// if present (dropping the column entirely once its set is empty).
func toggleColumnFilterValue(filters []app.ColumnFilter, col, val string) []app.ColumnFilter {
	for i, f := range filters {
		if f.Column != col {
			continue
		}
		for j, v := range f.Values {
			if v == val {
				f.Values = append(f.Values[:j], f.Values[j+1:]...)
				if len(f.Values) == 0 {
					return removeColumnFilter(filters, col)
				}
				filters[i] = f
				return filters
			}
		}
		f.Values = append(f.Values, val)
		filters[i] = f
		return filters
	}
	return append(filters, app.ColumnFilter{Column: col, Values: []string{val}})
}

// filterStatus renders a compact summary of whichever filter is active
// (column filters or free-text search), or "" if neither is active.
func (m Model) filterStatus() string {
	if len(m.columnFilters) > 0 {
		parts := make([]string, 0, len(m.columnFilters))
		for _, f := range m.columnFilters {
			parts = append(parts, fmt.Sprintf("%s=%s", f.Column, strings.Join(f.Values, ",")))
		}
		return fmt.Sprintf("Filters: %s (%d results)", strings.Join(parts, " AND "), len(m.visibleServers()))
	}
	if m.activeSearch != "" {
		return fmt.Sprintf("Filter: %q (%d results)", m.activeSearch, len(m.visibleServers()))
	}
	return ""
}

func (m Model) handleAddLabelKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case isKey(msg, KeyEscape):
		m.mode = ModeNormal
		return m, nil
	case isKey(msg, KeyEnter):
		key, value, err := m.labelInput.Value()
		if err != nil {
			m.err = err
			return m, nil
		}
		hostname := m.labelInput.hostname
		m.mode = ModeNormal
		return m, func() tea.Msg {
			return labelAddedMsg{hostname: hostname, key: key, value: value}
		}
	}

	var cmd tea.Cmd
	m.labelInput, cmd = m.labelInput.Update(msg)
	return m, cmd
}

// handleDeleteLabelKey drives the 'd' picker. It stays open after a delete so
// several labels can be removed in a row, closing once none are left.
func (m Model) handleDeleteLabelKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case isKey(msg, KeyEscape):
		m.mode = ModeNormal
		return m, nil
	case isKey(msg, KeyDown, KeyDownArrow, KeyCtrlNext):
		m.labelDeleter = m.labelDeleter.moveDown()
		return m, nil
	case isKey(msg, KeyUp, KeyUpArrow, KeyCtrlPrev):
		m.labelDeleter = m.labelDeleter.moveUp()
		return m, nil
	case isKey(msg, KeyEnter, KeyClearFilter):
		key := m.labelDeleter.HighlightedKey()
		if key == "" {
			return m, nil
		}
		hostname := m.labelDeleter.hostname
		if err := m.service.DeleteLabel(hostname, key); err != nil {
			m.err = err
			return m, nil
		}
		m.err = nil
		m.labelDeleter = m.labelDeleter.without(key)
		if m.labelDeleter.Empty() {
			m.mode = ModeNormal
		}
		m.status = fmt.Sprintf("Deleted %s from %s", key, hostname)
		return m, m.loadServersCmd()
	}
	return m, nil
}

func (m Model) handleImportLabelsKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case isKey(msg, KeyEscape):
		m.mode = ModeNormal
		return m, nil
	case isKey(msg, KeyEnter):
		source := m.importInput.Value()
		if source == "" {
			m.err = fmt.Errorf("import source cannot be empty")
			return m, nil
		}
		m.mode = ModeNormal
		m.err = nil
		m.status = "Importing labels..."
		return m, m.importLabelsCmd(source)
	}

	var cmd tea.Cmd
	m.importInput, cmd = m.importInput.Update(msg)
	return m, cmd
}

func (m Model) handleAnsibleImportKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case isKey(msg, KeyEscape):
		m.mode = ModeNormal
		return m, nil
	case isKey(msg, KeyEnter):
		source := m.ansibleInput.Value()
		if source == "" {
			m.err = fmt.Errorf("inventory source cannot be empty")
			return m, nil
		}
		m.mode = ModeNormal
		m.err = nil
		m.status = "Importing ansible inventory..."
		return m, m.importAnsibleCmd(source)
	}

	var cmd tea.Cmd
	m.ansibleInput, cmd = m.ansibleInput.Update(msg)
	return m, cmd
}

// handleImportSummaryKey keeps the post-import report on screen until it's
// dismissed, swallowing other keys so a stray j/k doesn't scroll the table
// out from under it.
func (m Model) handleImportSummaryKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if isKey(msg, KeyEscape, KeyEnter, KeyQuit) {
		m.mode = ModeNormal
		m.importReport = nil
		m.status = m.filterStatus()
	}
	return m, nil
}

func (m Model) handleExportLabelsKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case isKey(msg, KeyEscape):
		m.mode = ModeNormal
		return m, nil
	case isKey(msg, KeyEnter):
		path := m.exportInput.Value()
		if path == "" {
			m.err = fmt.Errorf("export path cannot be empty")
			return m, nil
		}
		return m.exportLabelsToFile(path)
	}

	var cmd tea.Cmd
	m.exportInput, cmd = m.exportInput.Update(msg)
	return m, cmd
}

// exportLabelsToFile writes the current cluster's user labels to path,
// choosing YAML or TOML based on the file extension (.toml → TOML, else
// YAML).
func (m Model) exportLabelsToFile(path string) (tea.Model, tea.Cmd) {
	m.mode = ModeNormal

	data, err := m.service.ExportLabels()
	if err != nil {
		m.err = err
		return m, nil
	}

	f, err := os.Create(path)
	if err != nil {
		m.err = err
		return m, nil
	}
	defer f.Close()

	if strings.HasSuffix(strings.ToLower(path), ".toml") {
		err = labels.ExportToTOML(f, data)
	} else {
		err = labels.ExportToYAML(f, data)
	}
	if err != nil {
		m.err = err
		return m, nil
	}

	m.err = nil
	m.status = fmt.Sprintf("Exported labels to %s", path)
	return m, nil
}

func (m Model) View() string {
	if !m.ready {
		return fmt.Sprintf("\n  %s %s\n", m.spinner.View(), stylePrompt.Render("Loading servers..."))
	}

	var s string

	s += m.renderTitle() + "\n"

	if len(m.servers) == 0 {
		s += styleWarning.Render("No servers found. Press 'r' to refresh or check your tsh login.") + "\n"
		s += m.renderStatusBar()
		return s
	}

	// Table
	s += m.table.View() + "\n"

	// Mode-specific overlays
	switch m.mode {
	case ModeAddLabel:
		s += m.labelInput.View() + "\n"
	case ModeDeleteLabel:
		s += m.labelDeleter.View()
	case ModeSearch:
		s += m.searchInput.View() + "\n"
	case ModeColumnFilter, ModeColumnFilterValue:
		s += m.colSelector.View(m.columnFilters)
	case ModeSaveFilterSet:
		s += m.filterSetInput.View() + "\n"
	case ModeFilterSetList:
		s += filterSetListView(m.filterSetItems, m.filterSetCursor)
	case ModeImportLabels:
		s += m.importInput.View() + "\n"
	case ModeExportLabels:
		s += m.exportInput.View() + "\n"
	case ModeImportAnsible:
		s += m.ansibleInput.View() + "\n"
	case ModeImportSummary:
		if m.importReport != nil {
			s += importSummaryView(*m.importReport, m.height)
		} else {
			s += m.renderStatusBar()
		}
	default:
		s += m.renderStatusBar()
	}

	return s
}

// visibleServers returns m.servers narrowed by whichever filter is active.
// Column filters and free-text search are mutually exclusive.
func (m Model) visibleServers() []app.ServerView {
	if len(m.columnFilters) > 0 {
		return app.FilterServers(m.servers, m.columnFilters)
	}
	if m.activeSearch != "" {
		return app.FilterServersByText(m.servers, m.activeSearch)
	}
	return m.servers
}

// SelectedServer returns the currently highlighted server, if any.
func (m Model) SelectedServer() *app.ServerView {
	row := m.table.HighlightedRow()
	hostname, ok := row.Data[colHostname].(string)
	if !ok || hostname == "" {
		return nil
	}
	for i := range m.servers {
		if m.servers[i].Hostname == hostname {
			return &m.servers[i]
		}
	}
	return nil
}

// activeFilterSetName returns the name of the filter set currently in effect:
// the one most recently applied or saved, as long as the filters haven't
// been changed since. Returns "" otherwise.
func (m Model) activeFilterSetName() string {
	if m.lastFilterSet == nil || !m.lastFilterSet.Matches(m.columnFilters, m.activeSearch) {
		return ""
	}
	return m.lastFilterSet.Name
}

// handleConnect starts an SSH session for the highlighted (or singly
// checked) server, or — when more than one host is checked off — opens a
// tmux/rex window with one pane per checked host (see toggleSelection),
// named after the active filter set if there is one.
func (m Model) handleConnect() (tea.Model, tea.Cmd) {
	if len(m.selectedHosts) > 1 {
		hosts := make([]string, 0, len(m.selectedHosts))
		for h := range m.selectedHosts {
			hosts = append(hosts, h)
		}
		sort.Strings(hosts)
		login := m.service.DefaultLogin()
		title := m.activeFilterSetName()
		m.selectedHosts = map[string]bool{}
		m.table = m.rebuildTable()
		return m, func() tea.Msg {
			opened := fmt.Sprintf("Opened %s panes for %d hosts", m.multiplexer, len(hosts))
			if err := m.service.OpenMultiSSHSessions(hosts, login, title); err != nil {
				var switchErr *multiplexer.SwitchError
				if errors.As(err, &switchErr) {
					return statusMsg{text: fmt.Sprintf("%s in a new tab (couldn't switch to it: %s)", opened, switchErr.Reason)}
				}
				return errMsg{err}
			}
			return statusMsg{text: opened}
		}
	}

	hostname := ""
	if len(m.selectedHosts) == 1 {
		for h := range m.selectedHosts {
			hostname = h
		}
	} else if sv := m.SelectedServer(); sv != nil {
		hostname = sv.Hostname
	}
	if hostname == "" {
		return m, nil
	}

	login := m.service.DefaultLogin()
	cmd := m.service.SSHCmd(hostname, login)
	m.selectedHosts = map[string]bool{}
	m.table = m.rebuildTable()
	return m, tea.ExecProcess(cmd, func(err error) tea.Msg {
		if err != nil {
			return errMsg{err}
		}
		return nil
	})
}

// toggleSelection checks or unchecks the highlighted server for a multi-host
// connect. Only available when teash is running inside a tmux session or a
// rex pane (with that multiplexer installed); capped at
// multiplexer.MaxPanes hosts.
func (m Model) toggleSelection() (tea.Model, tea.Cmd) {
	if m.multiplexer == "" {
		m.status = "tmux/rex not detected (run teash inside a tmux session or rex pane to select multiple hosts)"
		return m, nil
	}
	sv := m.SelectedServer()
	if sv == nil {
		return m, nil
	}
	if m.selectedHosts[sv.Hostname] {
		delete(m.selectedHosts, sv.Hostname)
	} else {
		if len(m.selectedHosts) >= multiplexer.MaxPanes {
			m.status = fmt.Sprintf("Max %d hosts can be selected at once", multiplexer.MaxPanes)
			return m, nil
		}
		m.selectedHosts[sv.Hostname] = true
	}
	m.table = m.rebuildTable()
	return m, nil
}
