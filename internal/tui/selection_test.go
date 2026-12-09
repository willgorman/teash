package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/willgorman/teash/internal/app"
	"github.com/willgorman/teash/internal/cache"
	"github.com/willgorman/teash/internal/filtersets"
	"github.com/willgorman/teash/internal/labels"
	"github.com/willgorman/teash/internal/multiplexer"
	"github.com/willgorman/teash/internal/teleport"
)

func newSelectionTestModel(t *testing.T, muxAvailable bool) (Model, *multiplexer.MockClient) {
	t.Helper()
	return newSelectionTestModelWithMux(t, "tmux", muxAvailable)
}

func newSelectionTestModelWithMux(t *testing.T, muxName string, muxAvailable bool) (Model, *multiplexer.MockClient) {
	t.Helper()

	cacheStore := &cache.FileStore{BaseDir: t.TempDir()}
	labelStore := &labels.FileStore{BaseDir: t.TempDir()}
	filterSetStore := &filtersets.FileStore{BaseDir: t.TempDir()}
	svc := app.NewService(&teleport.MockClient{}, cacheStore, labelStore, filterSetStore)

	mockMux := &multiplexer.MockClient{
		NameValue:     muxName,
		AvailableFunc: func() bool { return muxAvailable },
	}
	svc.SetMultiplexers(mockMux)

	m := New(svc)
	m.servers = []app.ServerView{
		testServerView("host1", "10.0.0.1", "linux", nil),
		testServerView("host2", "10.0.0.2", "linux", nil),
		testServerView("host3", "10.0.0.3", "linux", nil),
		testServerView("host4", "10.0.0.4", "linux", nil),
		testServerView("host5", "10.0.0.5", "linux", nil),
	}
	m.ready = true
	m.width = 120
	m.height = 40
	m.table = m.rebuildTable()

	return m, mockMux
}

func pressSpace(t *testing.T, m Model) Model {
	t.Helper()
	got, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(" ")})
	return got.(Model)
}

func moveDown(t *testing.T, m Model) Model {
	t.Helper()
	got, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")})
	return got.(Model)
}

func TestToggleSelection_DisabledWithoutMultiplexer(t *testing.T) {
	m, _ := newSelectionTestModel(t, false)

	m = pressSpace(t, m)

	if len(m.selectedHosts) != 0 {
		t.Errorf("expected no selection without tmux, got %v", m.selectedHosts)
	}
	if m.status == "" {
		t.Error("expected a status message explaining why selection is unavailable")
	}
}

func TestToggleSelection_AddsAndRemoves(t *testing.T) {
	m, _ := newSelectionTestModel(t, true)

	m = pressSpace(t, m)
	sv := m.SelectedServer()
	if sv == nil || !m.selectedHosts[sv.Hostname] {
		t.Fatalf("expected highlighted host to be selected, got %v", m.selectedHosts)
	}

	// Toggle it back off.
	m = pressSpace(t, m)
	if len(m.selectedHosts) != 0 {
		t.Errorf("expected selection cleared, got %v", m.selectedHosts)
	}
}

func TestToggleSelection_CapsAtMaxPanes(t *testing.T) {
	m, _ := newSelectionTestModel(t, true)

	for range multiplexer.MaxPanes {
		m = pressSpace(t, m)
		m = moveDown(t, m)
	}
	if len(m.selectedHosts) != multiplexer.MaxPanes {
		t.Fatalf("expected %d hosts selected, got %d: %v", multiplexer.MaxPanes, len(m.selectedHosts), m.selectedHosts)
	}

	// One more selection attempt should be rejected.
	m = pressSpace(t, m)
	if len(m.selectedHosts) != multiplexer.MaxPanes {
		t.Errorf("expected selection to stay capped at %d, got %d", multiplexer.MaxPanes, len(m.selectedHosts))
	}
	if m.status == "" {
		t.Error("expected a status message explaining the cap")
	}
}

func TestHandleConnect_MultipleSelected_OpensMultiplexerPanes(t *testing.T) {
	m, mockMux := newSelectionTestModel(t, true)

	m = pressSpace(t, m)
	m = moveDown(t, m)
	m = pressSpace(t, m)

	if len(m.selectedHosts) != 2 {
		t.Fatalf("expected 2 hosts selected, got %d", len(m.selectedHosts))
	}

	var gotCmds [][]string
	mockMux.OpenSSHPanesFunc = func(_ string, cmds [][]string) error {
		gotCmds = cmds
		return nil
	}

	updated, cmd := m.handleKey(tea.KeyMsg{Type: tea.KeyEnter})
	gm := updated.(Model)

	if len(gm.selectedHosts) != 0 {
		t.Errorf("expected selection cleared after connect, got %v", gm.selectedHosts)
	}
	if cmd == nil {
		t.Fatal("expected a command to be returned")
	}

	msg := cmd()
	if _, ok := msg.(statusMsg); !ok {
		t.Fatalf("expected statusMsg, got %#v", msg)
	}
	if len(gotCmds) != 2 {
		t.Fatalf("expected multiplexer to open 2 panes, got %#v", gotCmds)
	}
}

func TestHandleConnect_NoSelection_FallsBackToHighlighted(t *testing.T) {
	m, mockMux := newSelectionTestModel(t, true)

	mockMux.OpenSSHPanesFunc = func(_ string, cmds [][]string) error {
		t.Fatal("multiplexer should not be used for a single-host connect")
		return nil
	}

	_, cmd := m.handleKey(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("expected a command to be returned for the highlighted host")
	}
}

func TestHandleConnect_MultipleSelected_Rex(t *testing.T) {
	m, mockMux := newSelectionTestModelWithMux(t, "rex", true)

	if !strings.Contains(m.renderStatusBar(), "space:select(rex)") {
		t.Errorf("expected help text to advertise rex selection, got %q", m.renderStatusBar())
	}

	m = pressSpace(t, m)
	m = moveDown(t, m)
	m = pressSpace(t, m)

	opened := 0
	mockMux.OpenSSHPanesFunc = func(_ string, cmds [][]string) error {
		opened = len(cmds)
		return nil
	}

	_, cmd := m.handleKey(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("expected a command to be returned")
	}
	msg, ok := cmd().(statusMsg)
	if !ok {
		t.Fatalf("expected statusMsg, got %#v", msg)
	}
	if opened != 2 {
		t.Errorf("expected rex to open 2 panes, got %d", opened)
	}
	if !strings.Contains(msg.text, "rex") {
		t.Errorf("expected status to mention rex, got %q", msg.text)
	}
}

func TestHandleConnect_SwitchErrorIsStatusNotError(t *testing.T) {
	m, mockMux := newSelectionTestModelWithMux(t, "rex", true)

	m = pressSpace(t, m)
	m = moveDown(t, m)
	m = pressSpace(t, m)

	mockMux.OpenSSHPanesFunc = func(_ string, cmds [][]string) error {
		return &multiplexer.SwitchError{Reason: "remote control is off"}
	}

	_, cmd := m.handleKey(tea.KeyMsg{Type: tea.KeyEnter})
	msg, ok := cmd().(statusMsg)
	if !ok {
		t.Fatalf("expected statusMsg, got %#v", msg)
	}
	if !strings.Contains(msg.text, "remote control is off") {
		t.Errorf("expected status to explain why the tab wasn't switched to, got %q", msg.text)
	}
}

// connectTitle checks off the first two visible hosts, presses enter, and
// returns the window title passed to the multiplexer.
func connectTitle(t *testing.T, m Model, mockMux *multiplexer.MockClient) string {
	t.Helper()
	m = pressSpace(t, m)
	m = moveDown(t, m)
	m = pressSpace(t, m)

	title := "<not called>"
	mockMux.OpenSSHPanesFunc = func(got string, cmds [][]string) error {
		title = got
		return nil
	}
	_, cmd := m.handleKey(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("expected a command to be returned")
	}
	cmd()
	return title
}

func applyFilterSet(t *testing.T, m Model, name string) Model {
	t.Helper()
	if err := m.service.SaveGlobalFilterSet(name, nil, "host"); err != nil {
		t.Fatalf("SaveGlobalFilterSet: %v", err)
	}
	got, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("f")})
	got, _ = got.(Model).handleKey(tea.KeyMsg{Type: tea.KeyEnter})
	return got.(Model)
}

func TestHandleConnect_NoFilterSet_EmptyTitle(t *testing.T) {
	m, mockMux := newSelectionTestModel(t, true)
	if got := connectTitle(t, m, mockMux); got != "" {
		t.Errorf("title = %q, want empty so the multiplexer names the window", got)
	}
}

func TestHandleConnect_AppliedFilterSet_UsedAsTitle(t *testing.T) {
	m, mockMux := newSelectionTestModel(t, true)
	m = applyFilterSet(t, m, "all hosts")

	if got := connectTitle(t, m, mockMux); got != "all hosts" {
		t.Errorf("title = %q, want the applied filter set's name", got)
	}
}

func TestHandleConnect_SavedFilterSet_UsedAsTitle(t *testing.T) {
	m, mockMux := newSelectionTestModel(t, true)
	m.activeSearch = "host"
	m.table = m.rebuildTable()

	got, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("s")})
	m = got.(Model)
	m = typeString(t, m, "my hosts")
	got, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyEnter})
	m = got.(Model)

	if title := connectTitle(t, m, mockMux); title != "my hosts" {
		t.Errorf("title = %q, want the just-saved filter set's name", title)
	}
}

func TestHandleConnect_FilterChangedAfterApply_EmptyTitle(t *testing.T) {
	m, mockMux := newSelectionTestModel(t, true)
	m = applyFilterSet(t, m, "all hosts")

	m.activeSearch = "hos" // still matches every host, but no longer the saved set
	m.table = m.rebuildTable()

	if got := connectTitle(t, m, mockMux); got != "" {
		t.Errorf("title = %q, want empty once the filters no longer match the set", got)
	}
}
