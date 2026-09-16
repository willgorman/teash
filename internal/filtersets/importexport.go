package filtersets

import (
	"fmt"
	"io"
	"net/http"
	"os"

	"github.com/BurntSushi/toml"
	"gopkg.in/yaml.v3"
)

// ImportFromFile reads a YAML or TOML file and returns the parsed filter set data.
func ImportFromFile(path string) (Data, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Data{}, fmt.Errorf("reading import file: %w", err)
	}
	return parseImportData(raw)
}

// ImportFromURL fetches a URL and parses the content as YAML or TOML.
func ImportFromURL(url string) (Data, error) {
	resp, err := http.Get(url)
	if err != nil {
		return Data{}, fmt.Errorf("fetching %s: %w", url, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return Data{}, fmt.Errorf("fetching %s: HTTP %d", url, resp.StatusCode)
	}

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return Data{}, fmt.Errorf("reading response from %s: %w", url, err)
	}

	return parseImportData(raw)
}

func parseImportData(raw []byte) (Data, error) {
	// Try YAML first
	var result Data
	if err := yaml.Unmarshal(raw, &result); err == nil && (len(result.Global) > 0 || len(result.Clusters) > 0) {
		return result, nil
	}

	// Try TOML
	if _, err := toml.Decode(string(raw), &result); err == nil && (len(result.Global) > 0 || len(result.Clusters) > 0) {
		return result, nil
	}

	return Data{}, fmt.Errorf("unable to parse as YAML or TOML")
}

// ExportToYAML writes filter set data in YAML format to the given writer.
func ExportToYAML(w io.Writer, data Data) error {
	enc := yaml.NewEncoder(w)
	enc.SetIndent(2)
	if err := enc.Encode(data); err != nil {
		return fmt.Errorf("encoding YAML: %w", err)
	}
	return enc.Close()
}

// ExportToTOML writes filter set data in TOML format to the given writer.
func ExportToTOML(w io.Writer, data Data) error {
	enc := toml.NewEncoder(w)
	if err := enc.Encode(data); err != nil {
		return fmt.Errorf("encoding TOML: %w", err)
	}
	return nil
}
