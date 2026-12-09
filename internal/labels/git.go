package labels

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// gitSourcePrefix marks an import source as a git repository reference of
// the form git+<repo-url>//<path-in-repo>[#ref].
const gitSourcePrefix = "git+"

// IsGitSource reports whether source uses the git+ import scheme, i.e.
// git+<repo-url>//<path>[#ref].
func IsGitSource(source string) bool {
	return strings.HasPrefix(source, gitSourcePrefix)
}

// parseGitSpec splits a "git+<repo-url>//<path>[#ref]" source into the repo
// URL, the file path within the repo, and an optional ref (branch or tag).
// ref is empty when omitted, which clones the repo's default branch.
func parseGitSpec(source string) (repoURL, path, ref string, err error) {
	const usage = "expected git+<repo-url>//<path>[#ref]"
	spec := strings.TrimPrefix(source, gitSourcePrefix)

	if before, after, found := strings.Cut(spec, "#"); found {
		spec, ref = before, after
	}

	// The repo URL itself may contain "://" (e.g. https://host/repo.git),
	// so look for the path-separating "//" only after any URL scheme.
	rest := spec
	schemeLen := 0
	if idx := strings.Index(spec, "://"); idx != -1 {
		schemeLen = idx + len("://")
		rest = spec[schemeLen:]
	}
	idx := strings.LastIndex(rest, "//")
	if idx == -1 {
		return "", "", "", fmt.Errorf("invalid git import source %q: %s", source, usage)
	}
	repoURL, path = spec[:schemeLen+idx], rest[idx+2:]
	if repoURL == "" || path == "" {
		return "", "", "", fmt.Errorf("invalid git import source %q: %s", source, usage)
	}
	return repoURL, path, ref, nil
}

// FetchGitSource shallow-clones the repository named by source (of the form
// git+<repo-url>//<path-in-repo>[#ref]) into a temporary directory and calls
// fn with the absolute path of <path-in-repo> inside the clone. The path may
// name a file or a directory. The clone is removed once fn returns, so fn
// must read whatever it needs before returning.
func FetchGitSource(source string, fn func(localPath string) error) error {
	repoURL, path, ref, err := parseGitSpec(source)
	if err != nil {
		return err
	}

	tmpDir, err := os.MkdirTemp("", "teash-import-*")
	if err != nil {
		return fmt.Errorf("creating temp dir: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	args := []string{"clone", "--depth", "1", "--quiet"}
	if ref != "" {
		args = append(args, "--branch", ref)
	}
	args = append(args, repoURL, tmpDir)

	if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
		return fmt.Errorf("cloning %s: %w: %s", repoURL, err, strings.TrimSpace(string(out)))
	}

	full := filepath.Join(tmpDir, path)
	if _, err := os.Stat(full); err != nil {
		return fmt.Errorf("reading %s from %s: %w", path, repoURL, err)
	}

	return fn(full)
}

// ImportFromGit shallow-clones a git repository and parses a YAML/TOML file
// at the given path within it. source has the form
// git+<repo-url>//<path-in-repo>[#ref], e.g.
// git+https://github.com/org/repo.git//labels.yaml#main.
func ImportFromGit(source string) (ImportFile, error) {
	var result ImportFile
	err := FetchGitSource(source, func(localPath string) error {
		data, err := os.ReadFile(localPath)
		if err != nil {
			return fmt.Errorf("reading %s: %w", localPath, err)
		}
		result, err = parseImportData(data)
		return err
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
