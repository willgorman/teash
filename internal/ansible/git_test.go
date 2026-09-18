package ansible

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// requireGit skips the test if the git binary isn't available.
func requireGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git binary not available")
	}
}

// initInventoryRepo commits the inventory tree built by writeInventoryTree
// into a local git repo and returns the repo path, usable as a clone source.
func initInventoryRepo(t *testing.T) string {
	t.Helper()
	dir := filepath.Dir(writeInventoryTree(t)) // the tree's parent holds inv/

	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=teash-test",
			"GIT_AUTHOR_EMAIL=teash-test@example.com",
			"GIT_COMMITTER_NAME=teash-test",
			"GIT_COMMITTER_EMAIL=teash-test@example.com",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}

	run("init", "--quiet", "--initial-branch=main")
	run("add", ".")
	run("commit", "--quiet", "-m", "add inventory")
	return dir
}

func TestLoadFromGit_Directory(t *testing.T) {
	requireGit(t)
	repo := initInventoryRepo(t)

	inv, err := Load("git+"+repo+"//inv#main", LoadOptions{})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if len(inv.Sources) != 3 {
		t.Errorf("read %d files (%v), want 3", len(inv.Sources), inv.Sources)
	}
	if inv.Hosts["web1"] == nil || inv.Hosts["db1"] == nil {
		t.Errorf("expected the whole directory to be unioned, got %v", inv.HostNames())
	}
	// Sources name the repo path, not the temp clone that's already gone.
	for _, src := range inv.Sources {
		if !strings.HasPrefix(src, "git+"+repo) {
			t.Errorf("source %q should be reported relative to the git source", src)
		}
	}
}

func TestLoadFromGit_SingleFile(t *testing.T) {
	requireGit(t)
	repo := initInventoryRepo(t)

	inv, err := Load("git+"+repo+"//inv/east/prod/hosts.yaml", LoadOptions{})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if inv.Len() != 1 || inv.Hosts["web1"] == nil {
		t.Errorf("expected just web1, got %v", inv.HostNames())
	}
}

func TestLoadFromGit_MissingPath(t *testing.T) {
	requireGit(t)
	repo := initInventoryRepo(t)

	if _, err := Load("git+"+repo+"//no/such/dir", LoadOptions{}); err == nil {
		t.Fatal("expected an error for a path that isn't in the repo")
	}
}
