package tui

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/willgorman/teash/internal/app"
	"github.com/willgorman/teash/internal/cache"
	"github.com/willgorman/teash/internal/filtersets"
	"github.com/willgorman/teash/internal/labels"
	"github.com/willgorman/teash/internal/teleport"
)

// newDeleteLabelTestModel returns a ready model over testNodesJSON where web1
// carries two user labels (one shadowing teleport's "env") and db1 has none.
// web1 sorts after db1, so it's highlighted by moving down one row.
func newDeleteLabelTestModel(t *testing.T) Model {
	t.Helper()
	cacheStore := &cache.FileStore{BaseDir: t.TempDir()}
	labelStore := &labels.FileStore{BaseDir: t.TempDir()}
	filterSetStore := &filtersets.FileStore{BaseDir: t.TempDir()}

	svc := app.NewService(&teleport.MockClient{}, cacheStore, labelStore, filterSetStore)
	svc.SetCluster("cluster-a")
	if err := cacheStore.Put(&cache.Entry{
		Cluster:   "cluster-a",
		UpdatedAt: time.Now(),
		RawNodes:  json.RawMessage(testNodesJSON),
	}); err != nil {
		t.Fatalf("seeding cache: %v", err)
	}
	for key, value := range map[string]string{"role": "web", "env": "staging"} {
		if err := svc.SetLabel("web1", key, value); err != nil {
			t.Fatalf("seeding labels: %v", err)
		}
	}

	m := New(svc)
	m.width, m.height = 120, 40
	got, _ := m.Update(m.loadServersCmd()())
	return got.(Model)
}

// highlight moves the table cursor onto hostname.
func highlight(t *testing.T, m Model, hostname string) Model {
	t.Helper()
	for range m.servers {
		if sv := m.SelectedServer(); sv != nil && sv.Hostname == hostname {
			return m
		}
		got, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(KeyDown)})
		m = got.(Model)
	}
	t.Fatalf("could not highlight %q", hostname)
	return m
}

// runCmd feeds the message produced by cmd (e.g. a server reload) back into
// the model, as the bubbletea runtime would.
func runCmd(t *testing.T, m Model, cmd tea.Cmd) Model {
	t.Helper()
	if cmd == nil {
		return m
	}
	got, _ := m.Update(cmd())
	return got.(Model)
}

func pressKey(t *testing.T, m Model, msg tea.KeyMsg) (Model, tea.Cmd) {
	t.Helper()
	got, cmd := m.handleKey(msg)
	return got.(Model), cmd
}

func TestDeleteLabelKey_OpensPickerWithSortedUserLabels(t *testing.T) {
	m := highlight(t, newDeleteLabelTestModel(t), "web1")

	m, _ = pressKey(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("d")})
	if m.mode != ModeDeleteLabel {
		t.Fatalf("expected mode ModeDeleteLabel, got %v", m.mode)
	}
	if m.labelDeleter.hostname != "web1" {
		t.Errorf("expected picker for web1, got %q", m.labelDeleter.hostname)
	}
	// Only user labels are offered; teleport's region isn't deletable.
	if got, want := strings.Join(m.labelDeleter.keys, ","), "env,role"; got != want {
		t.Errorf("expected keys %q, got %q", want, got)
	}
	if m.labelDeleter.HighlightedKey() != "env" {
		t.Errorf("expected cursor on first key, got %q", m.labelDeleter.HighlightedKey())
	}

	view := m.View()
	for _, want := range []string{"Delete label from web1", "env:staging", "role:web"} {
		if !strings.Contains(view, want) {
			t.Errorf("expected view to contain %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, "region:US-WEST") {
		t.Errorf("expected teleport label not to be offered for deletion:\n%s", view)
	}
}

func TestDeleteLabelKey_NoUserLabels_ShowsStatus(t *testing.T) {
	m := highlight(t, newDeleteLabelTestModel(t), "db1")

	m, _ = pressKey(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("d")})
	if m.mode != ModeNormal {
		t.Fatalf("expected mode to stay Normal for a host without user labels, got %v", m.mode)
	}
	if !strings.Contains(m.status, "db1") {
		t.Errorf("expected status explaining db1 has no user labels, got %q", m.status)
	}
}

func TestDeleteLabel_EnterDeletesHighlightedAndStaysOpen(t *testing.T) {
	m := highlight(t, newDeleteLabelTestModel(t), "web1")
	m, _ = pressKey(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("d")})

	// Move to "role" and delete it.
	m, _ = pressKey(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")})
	if m.labelDeleter.HighlightedKey() != "role" {
		t.Fatalf("expected j to move to role, got %q", m.labelDeleter.HighlightedKey())
	}
	m, cmd := pressKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.err != nil {
		t.Fatalf("unexpected error: %v", m.err)
	}
	if m.mode != ModeDeleteLabel {
		t.Fatalf("expected picker to stay open while labels remain, got %v", m.mode)
	}
	if got := strings.Join(m.labelDeleter.keys, ","); got != "env" {
		t.Errorf("expected only env left in picker, got %q", got)
	}
	if m.labelDeleter.HighlightedKey() != "env" {
		t.Errorf("expected cursor clamped onto env, got %q", m.labelDeleter.HighlightedKey())
	}

	m = runCmd(t, m, cmd)
	if m.mode != ModeDeleteLabel {
		t.Errorf("expected reload not to close the picker, got %v", m.mode)
	}
	sv := m.SelectedServer()
	if sv == nil || sv.Hostname != "web1" {
		t.Fatalf("expected web1 to stay highlighted after reload, got %+v", sv)
	}
	if _, ok := sv.AllLabels["role"]; ok {
		t.Errorf("expected role to be gone from web1, got %v", sv.AllLabels)
	}
	for _, k := range m.labelKeys {
		if k == "role" {
			t.Errorf("expected role column to be dropped once no host has it, got %v", m.labelKeys)
		}
	}
}

func TestDeleteLabel_XDeletesAndLastDeleteCloses(t *testing.T) {
	m := highlight(t, newDeleteLabelTestModel(t), "web1")
	m, _ = pressKey(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("d")})

	m, cmd := pressKey(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")})
	m = runCmd(t, m, cmd)
	m, cmd = pressKey(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")})
	if m.mode != ModeNormal {
		t.Fatalf("expected picker to close after deleting the last label, got %v", m.mode)
	}
	m = runCmd(t, m, cmd)

	sv := m.SelectedServer()
	if sv == nil || sv.Hostname != "web1" {
		t.Fatalf("expected web1 to stay highlighted, got %+v", sv)
	}
	if len(sv.UserLabels) != 0 {
		t.Errorf("expected no user labels left on web1, got %v", sv.UserLabels)
	}
	// With the user override gone, teleport's own env value shows through.
	if sv.AllLabels["env"] != "prod" {
		t.Errorf("expected teleport env=prod to show through, got %q", sv.AllLabels["env"])
	}
}

func TestDeleteLabel_EscClosesWithoutDeleting(t *testing.T) {
	m := highlight(t, newDeleteLabelTestModel(t), "web1")
	m, _ = pressKey(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("d")})

	m, cmd := pressKey(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.mode != ModeNormal {
		t.Fatalf("expected esc to close the picker, got %v", m.mode)
	}
	if cmd != nil {
		t.Errorf("expected no command on esc")
	}
	export, err := m.service.ExportLabels()
	if err != nil {
		t.Fatalf("ExportLabels: %v", err)
	}
	if got := len(export["cluster-a"]["web1"]); got != 2 {
		t.Errorf("expected both web1 labels kept, got %d", got)
	}
}

func TestLabelDeleter_Navigation(t *testing.T) {
	ld := newLabelDeleter("web1", map[string]string{"c": "3", "a": "1", "b": "2"})

	ld = ld.moveUp()
	if ld.HighlightedKey() != "a" {
		t.Errorf("expected moveUp at top to stay on a, got %q", ld.HighlightedKey())
	}
	ld = ld.moveDown().moveDown().moveDown()
	if ld.HighlightedKey() != "c" {
		t.Errorf("expected moveDown to stop at c, got %q", ld.HighlightedKey())
	}
	ld = ld.without("c")
	if ld.HighlightedKey() != "b" {
		t.Errorf("expected cursor clamped to b after removing c, got %q", ld.HighlightedKey())
	}
	ld = ld.without("a").without("b")
	if !ld.Empty() || ld.HighlightedKey() != "" {
		t.Errorf("expected empty picker, got keys %v", ld.keys)
	}
}
