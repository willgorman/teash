package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/willgorman/teash/internal/labels"
)

func TestImportKey_OpensPrompt(t *testing.T) {
	m := newFilterSetTestModel(t)

	got, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("i")})
	gm := got.(Model)
	if gm.mode != ModeImportLabels {
		t.Fatalf("expected mode ModeImportLabels, got %v", gm.mode)
	}
}

func TestImportKey_EscapeCancels(t *testing.T) {
	m := newFilterSetTestModel(t)
	m.mode = ModeImportLabels

	got, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyEscape})
	gm := got.(Model)
	if gm.mode != ModeNormal {
		t.Fatalf("expected esc to return to ModeNormal, got %v", gm.mode)
	}
}

func TestImportKey_EmptySource_SetsError(t *testing.T) {
	m := newFilterSetTestModel(t)
	m.mode = ModeImportLabels
	m.importInput = newImportInput()

	got, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyEnter})
	gm := got.(Model)
	if gm.mode != ModeImportLabels {
		t.Fatalf("expected to stay in ModeImportLabels on empty source, got %v", gm.mode)
	}
	if gm.err == nil {
		t.Error("expected an error for empty import source")
	}
}

func TestImportKey_ValidFile_ImportsLabels(t *testing.T) {
	m := newFilterSetTestModel(t)

	path := filepath.Join(t.TempDir(), "labels.yaml")
	content := "cluster-a:\n  web1:\n    env: production\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("writing import file: %v", err)
	}

	got, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("i")})
	gm := got.(Model)
	gm = typeString(t, gm, path)

	got2, cmd := gm.handleKey(tea.KeyMsg{Type: tea.KeyEnter})
	gm2 := got2.(Model)
	if gm2.mode != ModeNormal {
		t.Fatalf("expected mode Normal after triggering import, got %v", gm2.mode)
	}
	if cmd == nil {
		t.Fatal("expected a command to perform the import")
	}

	msg := cmd()
	imported, ok := msg.(labelsImportedMsg)
	if !ok {
		t.Fatalf("expected labelsImportedMsg, got %T", msg)
	}
	if imported.err != nil {
		t.Fatalf("import failed: %v", imported.err)
	}

	labelData, err := gm2.service.ExportLabels()
	if err != nil {
		t.Fatalf("ExportLabels: %v", err)
	}
	if labelData["cluster-a"]["web1"]["env"] != "production" {
		t.Fatalf("expected imported label to be persisted, got %+v", labelData)
	}
}

func TestExportKey_OpensPrompt(t *testing.T) {
	m := newFilterSetTestModel(t)

	got, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("e")})
	gm := got.(Model)
	if gm.mode != ModeExportLabels {
		t.Fatalf("expected mode ModeExportLabels, got %v", gm.mode)
	}
}

func TestExportKey_EscapeCancels(t *testing.T) {
	m := newFilterSetTestModel(t)
	m.mode = ModeExportLabels

	got, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyEscape})
	gm := got.(Model)
	if gm.mode != ModeNormal {
		t.Fatalf("expected esc to return to ModeNormal, got %v", gm.mode)
	}
}

func TestExportKey_EmptyPath_SetsError(t *testing.T) {
	m := newFilterSetTestModel(t)
	m.mode = ModeExportLabels
	m.exportInput = newExportInput()

	got, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyEnter})
	gm := got.(Model)
	if gm.mode != ModeExportLabels {
		t.Fatalf("expected to stay in ModeExportLabels on empty path, got %v", gm.mode)
	}
	if gm.err == nil {
		t.Error("expected an error for empty export path")
	}
}

func TestExportKey_ValidPath_WritesYAML(t *testing.T) {
	m := newFilterSetTestModel(t)
	if err := m.service.SetLabel("web1", "env", "production"); err != nil {
		t.Fatalf("SetLabel: %v", err)
	}

	path := filepath.Join(t.TempDir(), "out.yaml")

	got, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("e")})
	gm := got.(Model)
	gm = typeString(t, gm, path)

	got2, _ := gm.handleKey(tea.KeyMsg{Type: tea.KeyEnter})
	gm2 := got2.(Model)
	if gm2.mode != ModeNormal {
		t.Fatalf("expected mode Normal after export, got %v", gm2.mode)
	}
	if gm2.err != nil {
		t.Fatalf("unexpected export error: %v", gm2.err)
	}

	data, err := labels.ImportFromFile(path)
	if err != nil {
		t.Fatalf("reading exported file: %v", err)
	}
	if data["cluster-a"]["web1"]["env"] != "production" {
		t.Fatalf("expected exported label roundtrip, got %+v", data)
	}
}

func TestExportKey_TomlExtension_WritesTOML(t *testing.T) {
	m := newFilterSetTestModel(t)
	if err := m.service.SetLabel("web1", "env", "production"); err != nil {
		t.Fatalf("SetLabel: %v", err)
	}

	path := filepath.Join(t.TempDir(), "out.toml")

	got, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("e")})
	gm := got.(Model)
	gm = typeString(t, gm, path)

	got2, _ := gm.handleKey(tea.KeyMsg{Type: tea.KeyEnter})
	gm2 := got2.(Model)
	if gm2.err != nil {
		t.Fatalf("unexpected export error: %v", gm2.err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading exported file: %v", err)
	}
	if !strings.Contains(string(raw), "[cluster-a") {
		t.Fatalf("expected TOML output, got: %s", raw)
	}
}
