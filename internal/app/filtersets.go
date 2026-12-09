package app

import (
	"fmt"
	"sort"
	"strings"

	"github.com/willgorman/teash/internal/filtersets"
)

// FilterSetItem is a saved filter set for display and re-application,
// indicating whether it's global (available in every cluster) or scoped to
// the active cluster.
type FilterSetItem struct {
	Name          string
	Global        bool
	ColumnFilters []ColumnFilter
	Search        string
}

// Matches reports whether cf and search are the same filters this set
// applies, ignoring the order of columns and of values within a column.
func (f FilterSetItem) Matches(cf []ColumnFilter, search string) bool {
	return f.Search == search && filterKey(f.ColumnFilters) == filterKey(cf)
}

// filterKey canonicalizes column filters into a comparable string, dropping
// columns with no values (they filter nothing).
func filterKey(cf []ColumnFilter) string {
	cols := make([]string, 0, len(cf))
	for _, f := range cf {
		if len(f.Values) == 0 {
			continue
		}
		vals := append([]string(nil), f.Values...)
		sort.Strings(vals)
		cols = append(cols, fmt.Sprintf("%q=%q", f.Column, vals))
	}
	sort.Strings(cols)
	return strings.Join(cols, ";")
}

func toColumnFilters(cf []filtersets.ColumnFilter) []ColumnFilter {
	if len(cf) == 0 {
		return nil
	}
	result := make([]ColumnFilter, len(cf))
	for i, f := range cf {
		result[i] = ColumnFilter{Column: f.Column, Values: append([]string(nil), f.Values...)}
	}
	return result
}

func fromColumnFilters(cf []ColumnFilter) []filtersets.ColumnFilter {
	if len(cf) == 0 {
		return nil
	}
	result := make([]filtersets.ColumnFilter, len(cf))
	for i, f := range cf {
		result[i] = filtersets.ColumnFilter{Column: f.Column, Values: append([]string(nil), f.Values...)}
	}
	return result
}

// SaveGlobalFilterSet saves a named filter set available in every cluster.
func (s *Service) SaveGlobalFilterSet(name string, cf []ColumnFilter, search string) error {
	return s.filterSets.SaveGlobal(filtersets.FilterSet{Name: name, ColumnFilters: fromColumnFilters(cf), Search: search})
}

// SaveClusterFilterSet saves a named filter set scoped to the active cluster.
func (s *Service) SaveClusterFilterSet(name string, cf []ColumnFilter, search string) error {
	return s.filterSets.SaveForCluster(s.cluster, filtersets.FilterSet{Name: name, ColumnFilters: fromColumnFilters(cf), Search: search})
}

// DeleteFilterSet removes a saved filter set, either global or scoped to the
// active cluster.
func (s *Service) DeleteFilterSet(name string, global bool) error {
	if global {
		return s.filterSets.DeleteGlobal(name)
	}
	return s.filterSets.DeleteForCluster(s.cluster, name)
}

// ListFilterSets returns saved filter sets available for the active cluster:
// global sets first, then cluster-scoped sets, each sorted by name.
func (s *Service) ListFilterSets() ([]FilterSetItem, error) {
	global, err := s.filterSets.GetGlobal()
	if err != nil {
		return nil, err
	}
	cluster, err := s.filterSets.GetForCluster(s.cluster)
	if err != nil {
		return nil, err
	}

	sort.Slice(global, func(i, j int) bool { return global[i].Name < global[j].Name })
	sort.Slice(cluster, func(i, j int) bool { return cluster[i].Name < cluster[j].Name })

	items := make([]FilterSetItem, 0, len(global)+len(cluster))
	for _, fs := range global {
		items = append(items, FilterSetItem{Name: fs.Name, Global: true, ColumnFilters: toColumnFilters(fs.ColumnFilters), Search: fs.Search})
	}
	for _, fs := range cluster {
		items = append(items, FilterSetItem{Name: fs.Name, Global: false, ColumnFilters: toColumnFilters(fs.ColumnFilters), Search: fs.Search})
	}
	return items, nil
}

// ImportFilterSets merges imported filter set data into the store.
func (s *Service) ImportFilterSets(data filtersets.Data) error {
	return s.filterSets.MergeData(data)
}

// ExportFilterSets returns all saved filter sets in import/export file format.
func (s *Service) ExportFilterSets() (filtersets.Data, error) {
	return s.filterSets.ExportData()
}
