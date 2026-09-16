package tui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/willgorman/teash/internal/app"
	"github.com/willgorman/teash/internal/cache"
	"github.com/willgorman/teash/internal/filtersets"
	"github.com/willgorman/teash/internal/labels"
	"github.com/willgorman/teash/internal/teleport"
)

func newFilterSetTestModel(t *testing.T) Model {
	t.Helper()
	cacheStore := &cache.FileStore{BaseDir: t.TempDir()}
	labelStore := &labels.FileStore{BaseDir: t.TempDir()}
	filterSetStore := &filtersets.FileStore{BaseDir: t.TempDir()}
	svc := app.NewService(&teleport.MockClient{}, cacheStore, labelStore, filterSetStore)
	svc.SetCluster("cluster-a")

	m := New(svc)
	m.servers = []app.ServerView{
		testServerView("web1", "10.0.0.1", "linux", map[string]string{"role": "web"}),
		testServerView("db1", "10.0.0.2", "linux", map[string]string{"role": "database"}),
	}
	m.ready = true
	m.width = 120
	m.height = 40
	m.table = m.rebuildTable()
	return m
}

func typeString(t *testing.T, m Model, s string) Model {
	t.Helper()
	for _, r := range s {
		got, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = got.(Model)
	}
	return m
}

func TestSaveFilterKey_NoActiveFilter_ShowsStatus(t *testing.T) {
	m := newFilterSetTestModel(t)

	got, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("s")})
	gm := got.(Model)
	if gm.mode != ModeNormal {
		t.Fatalf("expected mode to stay Normal with no active filter, got %v", gm.mode)
	}
	if gm.status == "" {
		t.Error("expected a status message explaining there's no active filter to save")
	}
}

func TestSaveFilterSet_ClusterScoped(t *testing.T) {
	m := newFilterSetTestModel(t)
	m.activeSearch = "web"

	got, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("s")})
	gm := got.(Model)
	if gm.mode != ModeSaveFilterSet {
		t.Fatalf("expected mode ModeSaveFilterSet, got %v", gm.mode)
	}

	gm = typeString(t, gm, "my-search")

	got2, _ := gm.handleKey(tea.KeyMsg{Type: tea.KeyEnter})
	gm2 := got2.(Model)
	if gm2.mode != ModeNormal {
		t.Fatalf("expected mode Normal after save, got %v", gm2.mode)
	}

	items, err := gm2.service.ListFilterSets()
	if err != nil {
		t.Fatalf("ListFilterSets: %v", err)
	}
	if len(items) != 1 || items[0].Name != "my-search" || items[0].Global || items[0].Search != "web" {
		t.Fatalf("expected cluster-scoped saved filter set, got %+v", items)
	}
}

func TestSaveFilterSet_GlobalScopedViaTab(t *testing.T) {
	m := newFilterSetTestModel(t)
	m.columnFilters = []app.ColumnFilter{{Column: "role", Values: []string{"web"}}}

	got, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("s")})
	gm := got.(Model)

	got2, _ := gm.handleKey(tea.KeyMsg{Type: tea.KeyTab})
	gm2 := got2.(Model)
	if !gm2.filterSetInput.global {
		t.Fatalf("expected tab to toggle scope to global")
	}

	gm2 = typeString(t, gm2, "prod-web")
	got3, _ := gm2.handleKey(tea.KeyMsg{Type: tea.KeyEnter})
	gm3 := got3.(Model)

	items, err := gm3.service.ListFilterSets()
	if err != nil {
		t.Fatalf("ListFilterSets: %v", err)
	}
	if len(items) != 1 || items[0].Name != "prod-web" || !items[0].Global {
		t.Fatalf("expected global saved filter set, got %+v", items)
	}
}

func TestSaveFilterSet_EmptyName_SetsError(t *testing.T) {
	m := newFilterSetTestModel(t)
	m.activeSearch = "web"

	got, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("s")})
	gm := got.(Model)

	got2, _ := gm.handleKey(tea.KeyMsg{Type: tea.KeyEnter})
	gm2 := got2.(Model)
	if gm2.mode != ModeSaveFilterSet {
		t.Fatalf("expected to stay in ModeSaveFilterSet on empty name, got %v", gm2.mode)
	}
	if gm2.err == nil {
		t.Error("expected an error for empty filter set name")
	}
}

func TestFilterSetsKey_OpensBrowser(t *testing.T) {
	m := newFilterSetTestModel(t)
	if err := m.service.SaveGlobalFilterSet("foo", nil, "bar"); err != nil {
		t.Fatalf("SaveGlobalFilterSet: %v", err)
	}

	got, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("f")})
	gm := got.(Model)
	if gm.mode != ModeFilterSetList {
		t.Fatalf("expected mode ModeFilterSetList, got %v", gm.mode)
	}
	if len(gm.filterSetItems) != 1 || gm.filterSetItems[0].Name != "foo" {
		t.Fatalf("expected saved filter set 'foo' listed, got %+v", gm.filterSetItems)
	}
}

func TestFilterSetList_ApplyRestoresFilter(t *testing.T) {
	m := newFilterSetTestModel(t)
	if err := m.service.SaveClusterFilterSet("web-only", []app.ColumnFilter{{Column: "role", Values: []string{"web"}}}, ""); err != nil {
		t.Fatalf("SaveClusterFilterSet: %v", err)
	}

	got, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("f")})
	gm := got.(Model)

	got2, _ := gm.handleKey(tea.KeyMsg{Type: tea.KeyEnter})
	gm2 := got2.(Model)
	if gm2.mode != ModeNormal {
		t.Fatalf("expected mode Normal after applying, got %v", gm2.mode)
	}
	if len(gm2.columnFilters) != 1 || gm2.columnFilters[0].Column != "role" {
		t.Fatalf("expected column filters restored from saved set, got %+v", gm2.columnFilters)
	}
}

func TestFilterSetList_DeleteRemovesEntry(t *testing.T) {
	m := newFilterSetTestModel(t)
	if err := m.service.SaveGlobalFilterSet("foo", nil, "x"); err != nil {
		t.Fatalf("SaveGlobalFilterSet: %v", err)
	}

	got, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("f")})
	gm := got.(Model)

	got2, _ := gm.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")})
	gm2 := got2.(Model)
	if len(gm2.filterSetItems) != 0 {
		t.Fatalf("expected filter set deleted from list, got %+v", gm2.filterSetItems)
	}

	items, err := gm2.service.ListFilterSets()
	if err != nil {
		t.Fatalf("ListFilterSets: %v", err)
	}
	if len(items) != 0 {
		t.Fatalf("expected filter set deleted from store, got %+v", items)
	}
}

func TestFilterSetList_EscapeCloses(t *testing.T) {
	m := newFilterSetTestModel(t)
	m.mode = ModeFilterSetList

	got, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyEscape})
	gm := got.(Model)
	if gm.mode != ModeNormal {
		t.Fatalf("expected esc to return to ModeNormal, got %v", gm.mode)
	}
}
