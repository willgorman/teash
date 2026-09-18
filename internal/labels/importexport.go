package labels

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"

	"github.com/BurntSushi/toml"
	"gopkg.in/yaml.v3"
)

// ImportFile maps cluster name → hostname → label key → label value.
type ImportFile = map[string]ServerLabels

// Import reads label data from source, which may be a local file path, an
// http(s) URL, or a git+ repository reference (see ImportFromGit).
func Import(source string) (ImportFile, error) {
	switch {
	case IsGitSource(source):
		return ImportFromGit(source)
	case isHTTPSource(source):
		return ImportFromURL(source)
	default:
		return ImportFromFile(source)
	}
}

func isHTTPSource(source string) bool {
	u, err := url.Parse(source)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https")
}

// ImportFromFile reads a YAML or TOML file and returns the parsed label data.
// The file format is detected by attempting YAML first, then TOML.
func ImportFromFile(path string) (ImportFile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading import file: %w", err)
	}
	return parseImportData(data)
}

// ImportFromURL fetches a URL and parses the content as YAML or TOML.
func ImportFromURL(url string) (ImportFile, error) {
	resp, err := http.Get(url)
	if err != nil {
		return nil, fmt.Errorf("fetching %s: %w", url, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetching %s: HTTP %d", url, resp.StatusCode)
	}

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("reading response from %s: %w", url, err)
	}

	return parseImportData(data)
}

func parseImportData(data []byte) (ImportFile, error) {
	// Try YAML first
	var result ImportFile
	if err := yaml.Unmarshal(data, &result); err == nil && len(result) > 0 {
		return result, nil
	}

	// Try TOML
	if _, err := toml.Decode(string(data), &result); err == nil && len(result) > 0 {
		return result, nil
	}

	if looksLikeAnsibleInventory(data) {
		return nil, fmt.Errorf("this looks like an ansible inventory; use `teash import-ansible <source>`")
	}

	return nil, fmt.Errorf("unable to parse as YAML or TOML")
}

// looksLikeAnsibleInventory reports whether data has the shape of an ansible
// inventory (a top-level "all" group holding hosts or child groups) rather
// than teash's cluster → host → labels mapping. Kept local rather than
// calling internal/ansible so that package can keep importing this one.
func looksLikeAnsibleInventory(data []byte) bool {
	var doc struct {
		All struct {
			Hosts    map[string]yaml.Node `yaml:"hosts"`
			Children map[string]yaml.Node `yaml:"children"`
		} `yaml:"all"`
	}
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return false
	}
	return len(doc.All.Hosts) > 0 || len(doc.All.Children) > 0
}

// ExportToYAML writes label data in YAML format to the given writer.
func ExportToYAML(w io.Writer, data ImportFile) error {
	enc := yaml.NewEncoder(w)
	enc.SetIndent(2)
	if err := enc.Encode(data); err != nil {
		return fmt.Errorf("encoding YAML: %w", err)
	}
	return enc.Close()
}

// ExportToTOML writes label data in TOML format to the given writer.
func ExportToTOML(w io.Writer, data ImportFile) error {
	enc := toml.NewEncoder(w)
	if err := enc.Encode(data); err != nil {
		return fmt.Errorf("encoding TOML: %w", err)
	}
	return nil
}
