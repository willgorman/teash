package ansible

import (
	"fmt"

	"gopkg.in/yaml.v3"
)

// maxGroupDepth bounds the children recursion. Inventories rarely nest more
// than a few levels; the guard only exists so a malformed file can't blow
// the stack.
const maxGroupDepth = 32

// rawGroup mirrors the on-disk shape of a group: nested child groups, plus
// the hosts belonging to this group. Host values are kept as yaml.Node so
// var values can be read verbatim (preserving e.g. "007" and "MISSING")
// instead of being coerced by the YAML scalar resolver.
type rawGroup struct {
	Children map[string]rawGroup  `yaml:"children"`
	Hosts    map[string]yaml.Node `yaml:"hosts"`
	Vars     map[string]yaml.Node `yaml:"vars"` // tolerated, ignored
}

// rawInventory is the top level of an inventory file. Sibling keys such as
// "_meta" have no field here and are ignored.
type rawInventory struct {
	All rawGroup `yaml:"all"`
}

// Parse reads a single inventory file. source names the file for error
// messages and for the import report's file count.
//
// Host vars are taken only from all.hosts (group vars aren't read); host
// entries under groups are expected to be empty maps. Group
// membership comes from all.children, recursively, so a host under both
// "prod" and its child "app_east" ends up in both. The keys of
// all.hosts are deliberately not treated as a group, so nothing picks up a
// meaningless "all" group.
func Parse(data []byte, source string) (*Inventory, error) {
	var raw rawInventory
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("parsing %s: %w", source, err)
	}
	if len(raw.All.Hosts) == 0 && len(raw.All.Children) == 0 {
		return nil, fmt.Errorf("%s: not an ansible inventory (no 'all' group with hosts or children)", source)
	}

	inv := NewInventory()
	if source != "" {
		inv.Sources = []string{source}
	}

	for name, node := range raw.All.Hosts {
		h := inv.host(name)
		for k, v := range scalarVars(node) {
			h.Vars[k] = v
		}
	}

	inv.addGroups(raw.All.Children, 0)

	return inv, nil
}

// addGroups walks the children tree, recording each group name on every host
// listed under it.
func (inv *Inventory) addGroups(children map[string]rawGroup, depth int) {
	if depth >= maxGroupDepth {
		return
	}
	for groupName, group := range children {
		for hostName := range group.Hosts {
			inv.host(hostName).AddGroup(groupName)
		}
		inv.addGroups(group.Children, depth+1)
	}
}

// scalarVars extracts the scalar key/value pairs of a host's var mapping,
// taking each value's source text verbatim. Non-scalar values (a list or a
// nested mapping) have no sensible single-line label representation and are
// skipped.
func scalarVars(node yaml.Node) map[string]string {
	if node.Kind != yaml.MappingNode {
		return nil
	}
	vars := make(map[string]string, len(node.Content)/2)
	for i := 0; i+1 < len(node.Content); i += 2 {
		key, value := node.Content[i], node.Content[i+1]
		if key.Kind != yaml.ScalarNode || value.Kind != yaml.ScalarNode {
			continue
		}
		vars[key.Value] = value.Value
	}
	return vars
}

// LooksLikeInventory reports whether data parses as an ansible inventory:
// a top-level "all" group holding hosts or child groups. It is a cheap
// shape check, not a full validation.
func LooksLikeInventory(data []byte) bool {
	var raw rawInventory
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return false
	}
	return len(raw.All.Hosts) > 0 || len(raw.All.Children) > 0
}
