package ansible

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeInventoryTree lays out a temp directory shaped like an inventory
// checkout: per-region/environment files under both default names, a
// subdirectory that repeats a subset, and unrelated files that must be
// ignored.
func writeInventoryTree(t *testing.T) string {
	t.Helper()
	root := t.TempDir()

	files := map[string]string{
		"inv/east/prod/hosts.yaml": `all:
  children:
    prod:
      children:
        app:
          hosts:
            web1: {}
      hosts:
        web1: {}
  hosts:
    web1:
      environment: Production
      region: us-east-1a
`,
		"inv/east/prod/inventory.yml": `all:
  children:
    drain:
      hosts:
        db1: {}
  hosts:
    db1:
      environment: Production
`,
		"inv/east/prod/rollout_b/hosts.yaml": `all:
  children:
    rollout_b:
      hosts:
        web1: {}
  hosts:
    web1:
      team: payments
`,
		"inv/README.md":  "not an inventory\n",
		"inv/notes.yaml": "all:\n  hosts:\n    ignored01: {}\n",
	}

	for name, content := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("writing %s: %v", name, err)
		}
	}
	return filepath.Join(root, "inv")
}

func TestLoadDir_FindsAllInventoryFilesRecursively(t *testing.T) {
	root := writeInventoryTree(t)

	inv, err := Load(root, LoadOptions{})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if len(inv.Sources) != 3 {
		t.Errorf("read %d files (%v), want 3", len(inv.Sources), inv.Sources)
	}
	if _, ok := inv.Hosts["ignored01"]; ok {
		t.Error("notes.yaml should not have been read")
	}

	web1 := inv.Hosts["web1"]
	if web1 == nil {
		t.Fatalf("web1 missing; got %v", inv.HostNames())
	}
	// Groups union across the region file and the subdirectory.
	if got := strings.Join(web1.Groups(), " "); got != "app prod rollout_b" {
		t.Errorf("groups = %q, want %q", got, "app prod rollout_b")
	}
	if web1.Vars["region"] != "us-east-1a" || web1.Vars["team"] != "payments" {
		t.Errorf("vars = %#v, want region and team merged from both files", web1.Vars)
	}
	if _, ok := inv.Hosts["db1"]; !ok {
		t.Error("expected inventory.yml to be read")
	}
}

func TestLoadDir_CustomFileNames(t *testing.T) {
	root := writeInventoryTree(t)

	inv, err := Load(root, LoadOptions{FileNames: []string{"notes.yaml"}})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if _, ok := inv.Hosts["ignored01"]; !ok {
		t.Errorf("expected notes.yaml to be read, got %v", inv.HostNames())
	}
	if _, ok := inv.Hosts["web1"]; ok {
		t.Error("expected hosts.yaml to be skipped when -files overrides the names")
	}
}

func TestLoadDir_NoInventoryFiles_Errors(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("hi"), 0o644); err != nil {
		t.Fatalf("writing README: %v", err)
	}

	_, err := Load(dir, LoadOptions{})
	if err == nil {
		t.Fatal("expected an error when a directory holds no inventory files")
	}
	if !strings.Contains(err.Error(), "no inventory files") {
		t.Errorf("error = %v, want it to explain no inventory files were found", err)
	}
}

func TestLoadFile_Single(t *testing.T) {
	root := writeInventoryTree(t)

	inv, err := Load(filepath.Join(root, "east", "prod", "hosts.yaml"), LoadOptions{})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if inv.Len() != 1 || inv.Hosts["web1"] == nil {
		t.Errorf("expected just web1, got %v", inv.HostNames())
	}
}

func TestLoad_MissingPath(t *testing.T) {
	if _, err := Load(filepath.Join(t.TempDir(), "nope"), LoadOptions{}); err == nil {
		t.Fatal("expected an error for a missing path")
	}
}

func TestLoad_HTTPSourceRejected(t *testing.T) {
	_, err := Load("https://example.com/inventory/hosts.yaml", LoadOptions{})
	if err == nil {
		t.Fatal("expected http(s) sources to be rejected")
	}
	if !strings.Contains(err.Error(), "git+") {
		t.Errorf("error = %v, want it to point at the supported source forms", err)
	}
}
