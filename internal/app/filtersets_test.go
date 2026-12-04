package app

import "testing"

func TestService_SaveAndListFilterSets(t *testing.T) {
	svc, _ := newTestService(t)
	svc.SetCluster("cluster-a")

	if err := svc.SaveGlobalFilterSet("prod-web", []ColumnFilter{{Column: "environment", Values: []string{"production"}}}, ""); err != nil {
		t.Fatalf("SaveGlobalFilterSet: %v", err)
	}
	if err := svc.SaveClusterFilterSet("linux-only", nil, "linux"); err != nil {
		t.Fatalf("SaveClusterFilterSet: %v", err)
	}

	items, err := svc.ListFilterSets()
	if err != nil {
		t.Fatalf("ListFilterSets: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("expected 2 filter sets, got %+v", items)
	}
	if !items[0].Global || items[0].Name != "prod-web" || len(items[0].ColumnFilters) != 1 {
		t.Errorf("expected global 'prod-web' with 1 column filter first, got %+v", items[0])
	}
	if items[1].Global || items[1].Name != "linux-only" || items[1].Search != "linux" {
		t.Errorf("expected cluster-scoped 'linux-only' with search 'linux' second, got %+v", items[1])
	}
}

func TestService_ListFilterSets_GlobalBeforeCluster(t *testing.T) {
	svc, _ := newTestService(t)
	svc.SetCluster("cluster-a")

	if err := svc.SaveClusterFilterSet("zzz-cluster", nil, "x"); err != nil {
		t.Fatalf("SaveClusterFilterSet: %v", err)
	}
	if err := svc.SaveGlobalFilterSet("aaa-global", nil, "y"); err != nil {
		t.Fatalf("SaveGlobalFilterSet: %v", err)
	}

	items, err := svc.ListFilterSets()
	if err != nil {
		t.Fatalf("ListFilterSets: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("expected 2 filter sets, got %+v", items)
	}
	if !items[0].Global || items[0].Name != "aaa-global" {
		t.Errorf("expected global set first, got %+v", items[0])
	}
	if items[1].Global || items[1].Name != "zzz-cluster" {
		t.Errorf("expected cluster set second, got %+v", items[1])
	}
}

func TestService_ListFilterSets_ClusterIsolation(t *testing.T) {
	svc, _ := newTestService(t)
	svc.SetCluster("cluster-a")
	if err := svc.SaveClusterFilterSet("only-a", nil, "a"); err != nil {
		t.Fatalf("SaveClusterFilterSet: %v", err)
	}

	svc.SetCluster("cluster-b")
	items, err := svc.ListFilterSets()
	if err != nil {
		t.Fatalf("ListFilterSets: %v", err)
	}
	if len(items) != 0 {
		t.Fatalf("expected cluster-b to have no filter sets, got %+v", items)
	}
}

func TestService_DeleteFilterSet(t *testing.T) {
	svc, _ := newTestService(t)
	svc.SetCluster("cluster-a")

	if err := svc.SaveGlobalFilterSet("foo", nil, "x"); err != nil {
		t.Fatalf("SaveGlobalFilterSet: %v", err)
	}
	if err := svc.DeleteFilterSet("foo", true); err != nil {
		t.Fatalf("DeleteFilterSet: %v", err)
	}

	items, err := svc.ListFilterSets()
	if err != nil {
		t.Fatalf("ListFilterSets: %v", err)
	}
	if len(items) != 0 {
		t.Fatalf("expected filter set deleted, got %+v", items)
	}
}

func TestService_ExportAndImportFilterSets(t *testing.T) {
	svc, _ := newTestService(t)
	svc.SetCluster("cluster-a")

	if err := svc.SaveGlobalFilterSet("foo", []ColumnFilter{{Column: "os", Values: []string{"linux"}}}, ""); err != nil {
		t.Fatalf("SaveGlobalFilterSet: %v", err)
	}

	data, err := svc.ExportFilterSets()
	if err != nil {
		t.Fatalf("ExportFilterSets: %v", err)
	}
	if len(data.Global) != 1 || data.Global[0].Name != "foo" {
		t.Fatalf("expected exported data to contain 'foo', got %+v", data)
	}

	svc2, _ := newTestService(t)
	svc2.SetCluster("cluster-a")
	if err := svc2.ImportFilterSets(data); err != nil {
		t.Fatalf("ImportFilterSets: %v", err)
	}

	items, err := svc2.ListFilterSets()
	if err != nil {
		t.Fatalf("ListFilterSets: %v", err)
	}
	if len(items) != 1 || items[0].Name != "foo" || len(items[0].ColumnFilters) != 1 {
		t.Fatalf("expected imported filter set 'foo', got %+v", items)
	}
}

func TestFilterSetItem_Matches(t *testing.T) {
	set := FilterSetItem{
		Name: "prod-web",
		ColumnFilters: []ColumnFilter{
			{Column: "env", Values: []string{"prod", "staging"}},
			{Column: "role", Values: []string{"web"}},
		},
	}

	tests := []struct {
		name   string
		cf     []ColumnFilter
		search string
		want   bool
	}{
		{
			name: "identical",
			cf:   []ColumnFilter{{Column: "env", Values: []string{"prod", "staging"}}, {Column: "role", Values: []string{"web"}}},
			want: true,
		},
		{
			name: "columns and values reordered",
			cf:   []ColumnFilter{{Column: "role", Values: []string{"web"}}, {Column: "env", Values: []string{"staging", "prod"}}},
			want: true,
		},
		{
			name: "empty column ignored",
			cf:   []ColumnFilter{{Column: "env", Values: []string{"prod", "staging"}}, {Column: "role", Values: []string{"web"}}, {Column: "os"}},
			want: true,
		},
		{
			name: "value removed",
			cf:   []ColumnFilter{{Column: "env", Values: []string{"prod"}}, {Column: "role", Values: []string{"web"}}},
			want: false,
		},
		{
			name: "column removed",
			cf:   []ColumnFilter{{Column: "env", Values: []string{"prod", "staging"}}},
			want: false,
		},
		{
			name:   "search differs",
			cf:     []ColumnFilter{{Column: "env", Values: []string{"prod", "staging"}}, {Column: "role", Values: []string{"web"}}},
			search: "web",
			want:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := set.Matches(tt.cf, tt.search); got != tt.want {
				t.Errorf("Matches() = %v, want %v", got, tt.want)
			}
		})
	}

	searchSet := FilterSetItem{Name: "s", Search: "web"}
	if !searchSet.Matches(nil, "web") {
		t.Error("expected search-only set to match the same search")
	}
	if searchSet.Matches(nil, "db") {
		t.Error("expected search-only set not to match a different search")
	}
}
