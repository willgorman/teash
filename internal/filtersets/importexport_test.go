package filtersets

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

const testYAML = `global:
  - name: prod-web
    columnFilters:
      - column: environment
        values:
          - production
      - column: role
        values:
          - web
clusters:
  cluster-a:
    - name: linux-only
      search: linux
`

const testTOML = `[[global]]
name = "prod-web"
[[global.columnFilters]]
column = "environment"
values = ["production"]

[clusters]
[[clusters.cluster-a]]
name = "linux-only"
search = "linux"
`

func TestImportFromFile_YAML(t *testing.T) {
	path := filepath.Join(t.TempDir(), "filter-sets.yaml")
	if err := os.WriteFile(path, []byte(testYAML), 0o644); err != nil {
		t.Fatalf("writing test file: %v", err)
	}

	result, err := ImportFromFile(path)
	if err != nil {
		t.Fatalf("ImportFromFile: %v", err)
	}

	if len(result.Global) != 1 || result.Global[0].Name != "prod-web" {
		t.Fatalf("expected global filter set 'prod-web', got %+v", result.Global)
	}
	if len(result.Global[0].ColumnFilters) != 2 {
		t.Errorf("expected 2 column filters, got %+v", result.Global[0].ColumnFilters)
	}
	if len(result.Clusters["cluster-a"]) != 1 || result.Clusters["cluster-a"][0].Name != "linux-only" {
		t.Errorf("expected cluster-a filter set 'linux-only', got %+v", result.Clusters["cluster-a"])
	}
}

func TestImportFromFile_TOML(t *testing.T) {
	path := filepath.Join(t.TempDir(), "filter-sets.toml")
	if err := os.WriteFile(path, []byte(testTOML), 0o644); err != nil {
		t.Fatalf("writing test file: %v", err)
	}

	result, err := ImportFromFile(path)
	if err != nil {
		t.Fatalf("ImportFromFile: %v", err)
	}

	if len(result.Global) != 1 || result.Global[0].Name != "prod-web" {
		t.Fatalf("expected global filter set 'prod-web', got %+v", result.Global)
	}
	if len(result.Clusters["cluster-a"]) != 1 || result.Clusters["cluster-a"][0].Name != "linux-only" {
		t.Errorf("expected cluster-a filter set 'linux-only', got %+v", result.Clusters["cluster-a"])
	}
}

func TestImportFromURL(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/yaml")
		w.Write([]byte(testYAML))
	}))
	defer server.Close()

	result, err := ImportFromURL(server.URL)
	if err != nil {
		t.Fatalf("ImportFromURL: %v", err)
	}

	if len(result.Global) != 1 || result.Global[0].Name != "prod-web" {
		t.Fatalf("expected global filter set 'prod-web', got %+v", result.Global)
	}
}

func TestImportFromURL_HTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	_, err := ImportFromURL(server.URL)
	if err == nil {
		t.Error("expected error for HTTP 404")
	}
}

func TestExportToYAML_Roundtrip(t *testing.T) {
	original := Data{
		Global: []FilterSet{
			{Name: "prod-web", ColumnFilters: []ColumnFilter{{Column: "environment", Values: []string{"production"}}}},
		},
		Clusters: map[string][]FilterSet{
			"cluster-a": {{Name: "linux-only", Search: "linux"}},
		},
	}

	var buf bytes.Buffer
	if err := ExportToYAML(&buf, original); err != nil {
		t.Fatalf("ExportToYAML: %v", err)
	}

	parsed, err := parseImportData(buf.Bytes())
	if err != nil {
		t.Fatalf("parsing exported YAML: %v", err)
	}

	if len(parsed.Global) != 1 || parsed.Global[0].Name != "prod-web" {
		t.Error("roundtrip mismatch for global filter set")
	}
	if len(parsed.Clusters["cluster-a"]) != 1 || parsed.Clusters["cluster-a"][0].Search != "linux" {
		t.Error("roundtrip mismatch for cluster filter set")
	}
}

func TestExportToTOML_Roundtrip(t *testing.T) {
	original := Data{
		Global: []FilterSet{
			{Name: "prod-web", ColumnFilters: []ColumnFilter{{Column: "environment", Values: []string{"production"}}}},
		},
	}

	var buf bytes.Buffer
	if err := ExportToTOML(&buf, original); err != nil {
		t.Fatalf("ExportToTOML: %v", err)
	}

	parsed, err := parseImportData(buf.Bytes())
	if err != nil {
		t.Fatalf("parsing exported TOML: %v", err)
	}

	if len(parsed.Global) != 1 || parsed.Global[0].Name != "prod-web" {
		t.Error("roundtrip mismatch for global filter set")
	}
}

func TestImportFromFile_NotFound(t *testing.T) {
	_, err := ImportFromFile("/nonexistent/file.yaml")
	if err == nil {
		t.Error("expected error for nonexistent file")
	}
}

func TestImportFromFile_InvalidFormat(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.txt")
	if err := os.WriteFile(path, []byte("this is not yaml or toml ][}{"), 0o644); err != nil {
		t.Fatalf("writing test file: %v", err)
	}

	_, err := ImportFromFile(path)
	if err == nil {
		t.Error("expected error for invalid format")
	}
}
