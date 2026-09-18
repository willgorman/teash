package tui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/willgorman/teash/internal/ansible"
	"github.com/willgorman/teash/internal/app"
	"github.com/willgorman/teash/internal/cache"
	"github.com/willgorman/teash/internal/filtersets"
	"github.com/willgorman/teash/internal/labels"
	"github.com/willgorman/teash/internal/teleport"
)

// testNodesJSON is a two-node `tsh ls --format=json` response, small enough
// to keep the expected match counts obvious.
const testNodesJSON = `[
  {
    "kind": "node",
    "metadata": {"name": "id-web1", "labels": {"env": "prod", "region": "US-WEST"}},
    "spec": {"hostname": "web1", "addr": "10.0.0.1", "cmd_labels": {"os": {"result": "Rocky Linux 9"}}}
  },
  {
    "kind": "node",
    "metadata": {"name": "id-db1", "labels": {"env": "prod", "region": "US-WEST"}},
    "spec": {"hostname": "db1", "addr": "10.0.0.2", "cmd_labels": {"os": {"result": "Rocky Linux 9"}}}
  }
]`

const testInventoryYAML = `_meta: {}
all:
  children:
    prod:
      children:
        app:
          hosts:
            web1: {}
      hosts:
        web1: {}
    storage:
      hosts:
        db1: {}
  hosts:
    web1:
      environment: Production
      region: us-east-1a
    db1:
      environment: Lab
`

// newAnsibleTestModel returns a ready model whose cache holds testNodesJSON,
// so an ansible import has a host list to reconcile against.
func newAnsibleTestModel(t *testing.T) Model {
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

	m := New(svc)
	m.width, m.height = 120, 40
	got, _ := m.Update(m.loadServersCmd()())
	return got.(Model)
}

// writeTestInventoryDir writes testInventoryYAML into a nested directory, so
// the import exercises the directory walk rather than a single file.
func writeTestInventoryDir(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "us-east-1")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "hosts.yaml"), []byte(testInventoryYAML), 0o644); err != nil {
		t.Fatalf("writing hosts.yaml: %v", err)
	}
	return root
}

func TestAnsibleImportKey_OpensPrompt(t *testing.T) {
	m := newAnsibleTestModel(t)

	got, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("I")})
	gm := got.(Model)
	if gm.mode != ModeImportAnsible {
		t.Fatalf("expected mode ModeImportAnsible, got %v", gm.mode)
	}
	// Lowercase 'i' still opens the plain label import.
	got, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("i")})
	if gm := got.(Model); gm.mode != ModeImportLabels {
		t.Fatalf("expected 'i' to open ModeImportLabels, got %v", gm.mode)
	}
}

func TestAnsibleImportKey_EscapeCancels(t *testing.T) {
	m := newAnsibleTestModel(t)
	m.mode = ModeImportAnsible
	m.ansibleInput = newAnsibleImportInput()

	got, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyEscape})
	if gm := got.(Model); gm.mode != ModeNormal {
		t.Fatalf("expected esc to return to ModeNormal, got %v", gm.mode)
	}
}

func TestAnsibleImportKey_EmptySource_SetsError(t *testing.T) {
	m := newAnsibleTestModel(t)
	m.mode = ModeImportAnsible
	m.ansibleInput = newAnsibleImportInput()

	got, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyEnter})
	gm := got.(Model)
	if gm.mode != ModeImportAnsible {
		t.Fatalf("expected to stay in ModeImportAnsible on an empty source, got %v", gm.mode)
	}
	if gm.err == nil {
		t.Error("expected an error for an empty inventory source")
	}
}

func TestAnsibleImport_ValidDir_ShowsSummary(t *testing.T) {
	m := newAnsibleTestModel(t)
	dir := writeTestInventoryDir(t)

	got, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("I")})
	gm := typeString(t, got.(Model), dir)

	got2, cmd := gm.handleKey(tea.KeyMsg{Type: tea.KeyEnter})
	gm2 := got2.(Model)
	if gm2.mode != ModeNormal {
		t.Fatalf("expected mode Normal while the import runs, got %v", gm2.mode)
	}
	if cmd == nil {
		t.Fatal("expected a command to perform the import")
	}

	msg := cmd()
	imported, ok := msg.(ansibleImportedMsg)
	if !ok {
		t.Fatalf("expected ansibleImportedMsg, got %T", msg)
	}
	if imported.err != nil {
		t.Fatalf("import failed: %v", imported.err)
	}
	if imported.report.Matched != 2 {
		t.Errorf("Matched = %d, want 2", imported.report.Matched)
	}

	got3, _ := gm2.Update(msg)
	gm3 := got3.(Model)
	if gm3.mode != ModeImportSummary {
		t.Fatalf("expected ModeImportSummary after a successful import, got %v", gm3.mode)
	}
	if gm3.importReport == nil || gm3.importReport.Matched != 2 {
		t.Fatalf("expected the report to be stored, got %+v", gm3.importReport)
	}
	if !strings.Contains(gm3.View(), "Matched") {
		t.Errorf("expected the summary overlay to be rendered:\n%s", gm3.View())
	}

	// The reload triggered by the import overwrites m.status, so the
	// summary has to survive in the overlay rather than the status bar.
	got4, _ := gm3.Update(gm3.loadServersCmd()())
	gm4 := got4.(Model)
	if gm4.mode != ModeImportSummary {
		t.Fatalf("expected the summary to survive the table reload, got mode %v", gm4.mode)
	}
	if !strings.Contains(gm4.View(), "Matched") {
		t.Errorf("expected the summary to still be rendered after the reload:\n%s", gm4.View())
	}
	if !contains(gm4.labelKeys, ansible.GroupsLabelKey) {
		t.Errorf("expected the reload to pick up the new column, got %v", gm4.labelKeys)
	}

	// The labels really landed, keyed by tsh hostname.
	stored, err := gm3.service.ExportLabels()
	if err != nil {
		t.Fatalf("ExportLabels: %v", err)
	}
	if got := stored["cluster-a"]["web1"][ansible.GroupsLabelKey]; got != "app prod" {
		t.Errorf("web1 groups = %q, want %q", got, "app prod")
	}
}

func TestImportSummary_AnyKeyDismisses(t *testing.T) {
	m := newAnsibleTestModel(t)
	report := ansible.Report{InventoryHosts: 2, MatchStats: ansible.MatchStats{Matched: 2}}
	m.mode = ModeImportSummary
	m.importReport = &report

	// Keys that aren't a dismiss are swallowed, leaving the overlay up.
	got, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")})
	if gm := got.(Model); gm.mode != ModeImportSummary {
		t.Fatalf("expected the summary to stay up, got mode %v", gm.mode)
	}

	for _, key := range []tea.KeyMsg{
		{Type: tea.KeyEscape},
		{Type: tea.KeyEnter},
		{Type: tea.KeyRunes, Runes: []rune("q")},
	} {
		got, _ := m.handleKey(key)
		gm := got.(Model)
		if gm.mode != ModeNormal {
			t.Errorf("key %v: expected ModeNormal, got %v", key, gm.mode)
		}
		if gm.importReport != nil {
			t.Errorf("key %v: expected the report to be cleared", key)
		}
	}
}

func TestAnsibleImport_Error_SetsErr(t *testing.T) {
	m := newAnsibleTestModel(t)
	missing := filepath.Join(t.TempDir(), "no-such-inventory")

	got, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("I")})
	gm := typeString(t, got.(Model), missing)

	_, cmd := gm.handleKey(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("expected a command to perform the import")
	}
	msg := cmd()
	imported, ok := msg.(ansibleImportedMsg)
	if !ok {
		t.Fatalf("expected ansibleImportedMsg, got %T", msg)
	}
	if imported.err == nil {
		t.Fatal("expected an error for a missing inventory path")
	}

	got2, _ := m.Update(msg)
	gm2 := got2.(Model)
	if gm2.err == nil {
		t.Error("expected the error to be shown in the model")
	}
	if gm2.mode == ModeImportSummary {
		t.Error("expected no summary overlay for a failed import")
	}
}

func contains(values []string, want string) bool {
	for _, v := range values {
		if v == want {
			return true
		}
	}
	return false
}
