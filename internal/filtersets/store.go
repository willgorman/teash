// Package filtersets stores named, reusable sets of server filters (column
// filters and/or a free-text search query) so users can save and re-apply
// them later, either globally or scoped to a single Teleport cluster.
package filtersets

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// ColumnFilter mirrors app.ColumnFilter for serialization. It's a separate
// type (rather than importing app) to avoid an import cycle, since the app
// package depends on this one.
type ColumnFilter struct {
	Column string   `yaml:"column"`
	Values []string `yaml:"values"`
}

// FilterSet is a named, saved combination of column filters and/or a
// free-text search query.
type FilterSet struct {
	Name          string         `yaml:"name"`
	ColumnFilters []ColumnFilter `yaml:"columnFilters,omitempty"`
	Search        string         `yaml:"search,omitempty"`
}

// Data is the on-disk (and import/export) shape: filter sets available in
// every cluster ("global"), plus filter sets scoped to a specific cluster.
type Data struct {
	Global   []FilterSet            `yaml:"global,omitempty"`
	Clusters map[string][]FilterSet `yaml:"clusters,omitempty"`
}

// Store defines the interface for saved filter set operations.
type Store interface {
	GetGlobal() ([]FilterSet, error)
	GetForCluster(cluster string) ([]FilterSet, error)
	SaveGlobal(fs FilterSet) error
	SaveForCluster(cluster string, fs FilterSet) error
	DeleteGlobal(name string) error
	DeleteForCluster(cluster, name string) error
	MergeData(data Data) error
	ExportData() (Data, error)
}

// FileStore implements Store using a single local YAML file.
type FileStore struct {
	BaseDir string
}

// NewFileStore creates a FileStore at the default XDG data location.
func NewFileStore() (*FileStore, error) {
	base, err := DefaultBaseDir()
	if err != nil {
		return nil, err
	}
	return &FileStore{BaseDir: base}, nil
}

// DefaultBaseDir returns ~/.local/share/teash (or XDG_DATA_HOME/teash).
func DefaultBaseDir() (string, error) {
	dir := os.Getenv("XDG_DATA_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("determining home directory: %w", err)
		}
		dir = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(dir, "teash"), nil
}

func (fs *FileStore) path() string {
	return filepath.Join(fs.BaseDir, "filter-sets.yaml")
}

func (fs *FileStore) load() (Data, error) {
	raw, err := os.ReadFile(fs.path())
	if err != nil {
		if os.IsNotExist(err) {
			return Data{Clusters: map[string][]FilterSet{}}, nil
		}
		return Data{}, fmt.Errorf("reading filter sets: %w", err)
	}
	var d Data
	if err := yaml.Unmarshal(raw, &d); err != nil {
		return Data{}, fmt.Errorf("parsing filter sets: %w", err)
	}
	if d.Clusters == nil {
		d.Clusters = map[string][]FilterSet{}
	}
	return d, nil
}

func (fs *FileStore) save(d Data) error {
	if err := os.MkdirAll(fs.BaseDir, 0o755); err != nil {
		return fmt.Errorf("creating data directory: %w", err)
	}
	out, err := yaml.Marshal(d)
	if err != nil {
		return fmt.Errorf("marshaling filter sets: %w", err)
	}
	if err := os.WriteFile(fs.path(), out, 0o644); err != nil {
		return fmt.Errorf("writing filter sets: %w", err)
	}
	return nil
}

// upsert replaces the entry with the same name, or appends fs if none matches.
func upsert(list []FilterSet, fs FilterSet) []FilterSet {
	for i, existing := range list {
		if existing.Name == fs.Name {
			list[i] = fs
			return list
		}
	}
	return append(list, fs)
}

func remove(list []FilterSet, name string) []FilterSet {
	result := make([]FilterSet, 0, len(list))
	for _, fs := range list {
		if fs.Name != name {
			result = append(result, fs)
		}
	}
	return result
}

func (fs *FileStore) GetGlobal() ([]FilterSet, error) {
	d, err := fs.load()
	if err != nil {
		return nil, err
	}
	return d.Global, nil
}

func (fs *FileStore) GetForCluster(cluster string) ([]FilterSet, error) {
	d, err := fs.load()
	if err != nil {
		return nil, err
	}
	return d.Clusters[cluster], nil
}

func (fs *FileStore) SaveGlobal(item FilterSet) error {
	d, err := fs.load()
	if err != nil {
		return err
	}
	d.Global = upsert(d.Global, item)
	return fs.save(d)
}

func (fs *FileStore) SaveForCluster(cluster string, item FilterSet) error {
	d, err := fs.load()
	if err != nil {
		return err
	}
	d.Clusters[cluster] = upsert(d.Clusters[cluster], item)
	return fs.save(d)
}

func (fs *FileStore) DeleteGlobal(name string) error {
	d, err := fs.load()
	if err != nil {
		return err
	}
	d.Global = remove(d.Global, name)
	return fs.save(d)
}

func (fs *FileStore) DeleteForCluster(cluster, name string) error {
	d, err := fs.load()
	if err != nil {
		return err
	}
	d.Clusters[cluster] = remove(d.Clusters[cluster], name)
	return fs.save(d)
}

// MergeData upserts (by name) every global and per-cluster filter set in
// incoming into the store, leaving unrelated existing entries untouched.
func (fs *FileStore) MergeData(incoming Data) error {
	d, err := fs.load()
	if err != nil {
		return err
	}
	for _, item := range incoming.Global {
		d.Global = upsert(d.Global, item)
	}
	for cluster, items := range incoming.Clusters {
		for _, item := range items {
			d.Clusters[cluster] = upsert(d.Clusters[cluster], item)
		}
	}
	return fs.save(d)
}

func (fs *FileStore) ExportData() (Data, error) {
	return fs.load()
}
