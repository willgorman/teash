package ansible

import (
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/willgorman/teash/internal/labels"
)

// DefaultFileNames are the inventory file names looked for when the source
// is a directory.
var DefaultFileNames = []string{"hosts.yaml", "hosts.yml", "inventory.yaml", "inventory.yml"}

// LoadOptions tunes a directory walk.
type LoadOptions struct {
	// FileNames overrides DefaultFileNames.
	FileNames []string
}

func (o LoadOptions) fileNames() []string {
	if len(o.FileNames) == 0 {
		return DefaultFileNames
	}
	return o.FileNames
}

// Load reads an inventory from a local file, a local directory, or a
// git+<repo>//<path>[#ref] reference. A cluster's hosts are usually spread
// across several files, so a directory source walks the tree and unions
// everything it finds.
func Load(source string, opts LoadOptions) (*Inventory, error) {
	switch {
	case labels.IsGitSource(source):
		var inv *Inventory
		err := labels.FetchGitSource(source, func(localPath string) error {
			loaded, err := LoadPath(localPath, opts)
			if err != nil {
				return err
			}
			// The clone lives in a temp dir that's gone by the time the
			// report is printed, so name the files by their repo path.
			for i, src := range loaded.Sources {
				loaded.Sources[i] = source + strings.TrimPrefix(src, localPath)
			}
			inv = loaded
			return nil
		})
		if err != nil {
			return nil, err
		}
		return inv, nil
	case isHTTPSource(source):
		return nil, fmt.Errorf("http(s) inventory sources are not supported (an inventory is usually a directory of files); use a local path or git+<repo>//<dir>[#ref]")
	default:
		return LoadPath(source, opts)
	}
}

func isHTTPSource(source string) bool {
	u, err := url.Parse(source)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https")
}

// LoadPath reads an inventory from a local file or directory.
func LoadPath(path string, opts LoadOptions) (*Inventory, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("reading inventory source: %w", err)
	}
	if info.IsDir() {
		return LoadDir(path, opts)
	}
	return LoadFile(path)
}

// LoadFile reads and parses a single inventory file.
func LoadFile(path string) (*Inventory, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", path, err)
	}
	return Parse(data, path)
}

// LoadDir walks root recursively and merges every inventory file it finds.
// Files are parsed and merged one at a time, so a large tree never holds
// more than one file's contents in memory at once.
func LoadDir(root string, opts LoadOptions) (*Inventory, error) {
	wanted := make(map[string]bool)
	for _, name := range opts.fileNames() {
		wanted[name] = true
	}

	inv := NewInventory()
	found := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != root && d.Name() == ".git" {
				return fs.SkipDir
			}
			return nil
		}
		if !wanted[d.Name()] {
			return nil
		}
		one, err := LoadFile(path)
		if err != nil {
			return err
		}
		inv.Merge(one)
		found++
		return nil
	})
	if err != nil {
		return nil, err
	}
	if found == 0 {
		return nil, fmt.Errorf("no inventory files (%s) found under %s",
			strings.Join(opts.fileNames(), ", "), root)
	}
	return inv, nil
}
