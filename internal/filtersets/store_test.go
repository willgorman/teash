package filtersets

import "testing"

func newTestStore(t *testing.T) *FileStore {
	t.Helper()
	return &FileStore{BaseDir: t.TempDir()}
}

func TestFileStore_SaveAndGetGlobal(t *testing.T) {
	store := newTestStore(t)

	fs := FilterSet{Name: "prod-web", ColumnFilters: []ColumnFilter{{Column: "environment", Values: []string{"production"}}}}
	if err := store.SaveGlobal(fs); err != nil {
		t.Fatalf("SaveGlobal: %v", err)
	}

	got, err := store.GetGlobal()
	if err != nil {
		t.Fatalf("GetGlobal: %v", err)
	}
	if len(got) != 1 || got[0].Name != "prod-web" {
		t.Fatalf("expected 1 global filter set named prod-web, got %+v", got)
	}
}

func TestFileStore_SaveAndGetForCluster(t *testing.T) {
	store := newTestStore(t)

	fs := FilterSet{Name: "linux-only", Search: "linux"}
	if err := store.SaveForCluster("cluster-a", fs); err != nil {
		t.Fatalf("SaveForCluster: %v", err)
	}

	got, err := store.GetForCluster("cluster-a")
	if err != nil {
		t.Fatalf("GetForCluster: %v", err)
	}
	if len(got) != 1 || got[0].Search != "linux" {
		t.Fatalf("expected 1 cluster filter set with search 'linux', got %+v", got)
	}

	otherCluster, err := store.GetForCluster("cluster-b")
	if err != nil {
		t.Fatalf("GetForCluster cluster-b: %v", err)
	}
	if len(otherCluster) != 0 {
		t.Fatalf("expected cluster-b to have no filter sets, got %+v", otherCluster)
	}
}

func TestFileStore_SaveUpsertsByName(t *testing.T) {
	store := newTestStore(t)

	if err := store.SaveGlobal(FilterSet{Name: "foo", Search: "v1"}); err != nil {
		t.Fatalf("SaveGlobal 1: %v", err)
	}
	if err := store.SaveGlobal(FilterSet{Name: "foo", Search: "v2"}); err != nil {
		t.Fatalf("SaveGlobal 2: %v", err)
	}

	got, err := store.GetGlobal()
	if err != nil {
		t.Fatalf("GetGlobal: %v", err)
	}
	if len(got) != 1 || got[0].Search != "v2" {
		t.Fatalf("expected upsert to replace entry, got %+v", got)
	}
}

func TestFileStore_DeleteGlobal(t *testing.T) {
	store := newTestStore(t)

	if err := store.SaveGlobal(FilterSet{Name: "foo"}); err != nil {
		t.Fatalf("SaveGlobal: %v", err)
	}
	if err := store.SaveGlobal(FilterSet{Name: "bar"}); err != nil {
		t.Fatalf("SaveGlobal: %v", err)
	}
	if err := store.DeleteGlobal("foo"); err != nil {
		t.Fatalf("DeleteGlobal: %v", err)
	}

	got, err := store.GetGlobal()
	if err != nil {
		t.Fatalf("GetGlobal: %v", err)
	}
	if len(got) != 1 || got[0].Name != "bar" {
		t.Fatalf("expected only 'bar' to remain, got %+v", got)
	}
}

func TestFileStore_DeleteForCluster(t *testing.T) {
	store := newTestStore(t)

	if err := store.SaveForCluster("cluster-a", FilterSet{Name: "foo"}); err != nil {
		t.Fatalf("SaveForCluster: %v", err)
	}
	if err := store.DeleteForCluster("cluster-a", "foo"); err != nil {
		t.Fatalf("DeleteForCluster: %v", err)
	}

	got, err := store.GetForCluster("cluster-a")
	if err != nil {
		t.Fatalf("GetForCluster: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("expected no filter sets remaining, got %+v", got)
	}
}

func TestFileStore_MultiClusterIsolation(t *testing.T) {
	store := newTestStore(t)

	if err := store.SaveForCluster("cluster-a", FilterSet{Name: "foo", Search: "a"}); err != nil {
		t.Fatalf("SaveForCluster a: %v", err)
	}
	if err := store.SaveForCluster("cluster-b", FilterSet{Name: "foo", Search: "b"}); err != nil {
		t.Fatalf("SaveForCluster b: %v", err)
	}

	a, err := store.GetForCluster("cluster-a")
	if err != nil {
		t.Fatalf("GetForCluster a: %v", err)
	}
	b, err := store.GetForCluster("cluster-b")
	if err != nil {
		t.Fatalf("GetForCluster b: %v", err)
	}

	if len(a) != 1 || a[0].Search != "a" {
		t.Errorf("cluster-a: expected search 'a', got %+v", a)
	}
	if len(b) != 1 || b[0].Search != "b" {
		t.Errorf("cluster-b: expected search 'b', got %+v", b)
	}
}

func TestFileStore_MergeData(t *testing.T) {
	store := newTestStore(t)

	if err := store.SaveGlobal(FilterSet{Name: "existing", Search: "keep"}); err != nil {
		t.Fatalf("SaveGlobal: %v", err)
	}

	incoming := Data{
		Global: []FilterSet{{Name: "imported", Search: "new"}},
		Clusters: map[string][]FilterSet{
			"cluster-a": {{Name: "cluster-set", Search: "cluster"}},
		},
	}
	if err := store.MergeData(incoming); err != nil {
		t.Fatalf("MergeData: %v", err)
	}

	global, err := store.GetGlobal()
	if err != nil {
		t.Fatalf("GetGlobal: %v", err)
	}
	if len(global) != 2 {
		t.Fatalf("expected 2 global filter sets after merge, got %+v", global)
	}

	cluster, err := store.GetForCluster("cluster-a")
	if err != nil {
		t.Fatalf("GetForCluster: %v", err)
	}
	if len(cluster) != 1 || cluster[0].Name != "cluster-set" {
		t.Fatalf("expected cluster-a to have merged filter set, got %+v", cluster)
	}
}

func TestFileStore_ExportData(t *testing.T) {
	store := newTestStore(t)

	if err := store.SaveGlobal(FilterSet{Name: "foo"}); err != nil {
		t.Fatalf("SaveGlobal: %v", err)
	}
	if err := store.SaveForCluster("cluster-a", FilterSet{Name: "bar"}); err != nil {
		t.Fatalf("SaveForCluster: %v", err)
	}

	data, err := store.ExportData()
	if err != nil {
		t.Fatalf("ExportData: %v", err)
	}
	if len(data.Global) != 1 || data.Global[0].Name != "foo" {
		t.Errorf("expected global entry 'foo', got %+v", data.Global)
	}
	if len(data.Clusters["cluster-a"]) != 1 || data.Clusters["cluster-a"][0].Name != "bar" {
		t.Errorf("expected cluster-a entry 'bar', got %+v", data.Clusters)
	}
}

func TestFileStore_GetGlobal_Empty(t *testing.T) {
	store := newTestStore(t)

	got, err := store.GetGlobal()
	if err != nil {
		t.Fatalf("GetGlobal: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("expected empty slice, got %+v", got)
	}
}
