package labels

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestParseGitSpec(t *testing.T) {
	cases := []struct {
		name           string
		source         string
		wantRepo       string
		wantPath       string
		wantRef        string
		wantErrPresent bool
	}{
		{
			name:     "no ref",
			source:   "git+https://github.com/org/repo.git//labels.yaml",
			wantRepo: "https://github.com/org/repo.git",
			wantPath: "labels.yaml",
		},
		{
			name:     "with ref",
			source:   "git+https://github.com/org/repo.git//nested/labels.yaml#main",
			wantRepo: "https://github.com/org/repo.git",
			wantPath: "nested/labels.yaml",
			wantRef:  "main",
		},
		{
			name:           "missing separator",
			source:         "git+https://github.com/org/repo.git",
			wantErrPresent: true,
		},
		{
			name:           "empty path",
			source:         "git+https://github.com/org/repo.git//",
			wantErrPresent: true,
		},
		{
			name:           "empty repo",
			source:         "git+//labels.yaml",
			wantErrPresent: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo, path, ref, err := parseGitSpec(tc.source)
			if tc.wantErrPresent {
				if err == nil {
					t.Fatalf("expected error, got repo=%q path=%q ref=%q", repo, path, ref)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseGitSpec: %v", err)
			}
			if repo != tc.wantRepo || path != tc.wantPath || ref != tc.wantRef {
				t.Errorf("got repo=%q path=%q ref=%q, want repo=%q path=%q ref=%q",
					repo, path, ref, tc.wantRepo, tc.wantPath, tc.wantRef)
			}
		})
	}
}

func TestIsGitSource(t *testing.T) {
	if !isGitSource("git+https://example.com/repo.git//file.yaml") {
		t.Error("expected git+ prefixed source to be detected as git source")
	}
	if isGitSource("https://example.com/file.yaml") {
		t.Error("did not expect plain URL to be detected as git source")
	}
	if isGitSource("/local/path/file.yaml") {
		t.Error("did not expect local path to be detected as git source")
	}
}

// requireGit skips the test if the git binary isn't available.
func requireGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git binary not available")
	}
}

// initTestRepo creates a local git repo with a single committed labels.yaml
// file and returns its filesystem path, usable as a "clone" source.
func initTestRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()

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
	if err := os.WriteFile(filepath.Join(dir, "labels.yaml"), []byte(testYAML), 0o644); err != nil {
		t.Fatalf("writing labels.yaml: %v", err)
	}
	run("add", "labels.yaml")
	run("commit", "--quiet", "-m", "add labels")

	return dir
}

func TestImportFromGit(t *testing.T) {
	requireGit(t)
	repoPath := initTestRepo(t)

	result, err := ImportFromGit("git+" + repoPath + "//labels.yaml")
	if err != nil {
		t.Fatalf("ImportFromGit: %v", err)
	}

	if result["cluster-a"]["server1.example.com"]["environment"] != "production" {
		t.Error("expected production environment for server1")
	}
}

func TestImportFromGit_WithRef(t *testing.T) {
	requireGit(t)
	repoPath := initTestRepo(t)

	result, err := ImportFromGit("git+" + repoPath + "//labels.yaml#main")
	if err != nil {
		t.Fatalf("ImportFromGit: %v", err)
	}

	if result["cluster-b"]["server3.example.com"]["role"] != "database" {
		t.Error("expected database role for server3")
	}
}

func TestImportFromGit_MissingFile(t *testing.T) {
	requireGit(t)
	repoPath := initTestRepo(t)

	_, err := ImportFromGit("git+" + repoPath + "//nonexistent.yaml")
	if err == nil {
		t.Error("expected error for missing file in repo")
	}
}

func TestImportFromGit_InvalidRepo(t *testing.T) {
	requireGit(t)

	_, err := ImportFromGit("git+" + filepath.Join(t.TempDir(), "no-such-repo") + "//labels.yaml")
	if err == nil {
		t.Error("expected error for invalid repo path")
	}
}

func TestImport_Dispatch(t *testing.T) {
	requireGit(t)
	repoPath := initTestRepo(t)

	// git+ source dispatches to ImportFromGit
	result, err := Import("git+" + repoPath + "//labels.yaml")
	if err != nil {
		t.Fatalf("Import (git): %v", err)
	}
	if result["cluster-a"]["server1.example.com"]["role"] != "web" {
		t.Error("expected web role for server1 via git dispatch")
	}

	// local file path dispatches to ImportFromFile
	filePath := filepath.Join(t.TempDir(), "labels.yaml")
	if err := os.WriteFile(filePath, []byte(testYAML), 0o644); err != nil {
		t.Fatalf("writing test file: %v", err)
	}
	result, err = Import(filePath)
	if err != nil {
		t.Fatalf("Import (file): %v", err)
	}
	if result["cluster-a"]["server1.example.com"]["role"] != "web" {
		t.Error("expected web role for server1 via file dispatch")
	}
}
