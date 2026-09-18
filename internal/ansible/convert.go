package ansible

import (
	"fmt"
	"sort"
	"strings"
)

// GroupsLabelKey is the default label key holding a host's groups.
const GroupsLabelKey = "ansible_groups"

// MissingValue is a placeholder some inventory generators write for a host
// var whose real value is unknown. It carries no information, so vars set to
// it are skipped rather than imported as the literal string "MISSING".
const MissingValue = "MISSING"

// DefaultVarKeys are the host vars imported as labels when -vars isn't
// given: common inventory var names, so a host only gains the ones it sets.
// Vars that merely duplicate a fixed table column (ansible_host, os) are
// deliberately absent.
var DefaultVarKeys = []string{
	"environment", "role", "team",
	"datacenter", "zone", "region", "owner",
}

// reservedLabelKeys are label keys that would collide with the table's fixed
// columns (app.ColHostname/ColIP/ColOS). buildRows writes label values into
// the same table.RowData after the fixed columns, so a label named "os"
// would overwrite the OS column and produce two columns with the same key.
var reservedLabelKeys = map[string]bool{"hostname": true, "ip": true, "os": true}

// VarMapping imports the host var Var as the label key LabelKey.
type VarMapping struct {
	Var      string
	LabelKey string
}

// ParseVarSpecs parses a -vars value: a comma-separated list of host vars,
// each optionally renamed with <var>:<label-key>. An empty spec returns nil,
// meaning "use DefaultVarKeys"; "none" returns an empty (non-nil) slice,
// meaning "import no var labels at all".
func ParseVarSpecs(spec string) ([]VarMapping, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return nil, nil
	}
	if strings.EqualFold(spec, "none") {
		return []VarMapping{}, nil
	}

	var mappings []VarMapping
	for _, part := range strings.Split(spec, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		name, labelKey, renamed := strings.Cut(part, ":")
		name = strings.TrimSpace(name)
		if renamed {
			labelKey = strings.TrimSpace(labelKey)
		} else {
			labelKey = name
		}
		if name == "" || labelKey == "" {
			return nil, fmt.Errorf("invalid var spec %q: expected <var> or <var>:<label-key>", part)
		}
		mappings = append(mappings, VarMapping{Var: name, LabelKey: labelKey})
	}
	if len(mappings) == 0 {
		return nil, fmt.Errorf("invalid var spec %q: no vars listed (use \"none\" to import no var labels)", spec)
	}
	return mappings, nil
}

// Options controls how an Inventory is converted to labels.
type Options struct {
	// GroupsKey is the label key for the joined group list. Empty means
	// GroupsLabelKey; "none" skips group labels entirely.
	GroupsKey string
	// Vars selects which host vars become labels. nil means DefaultVarKeys;
	// an empty non-nil slice means none.
	Vars []VarMapping
	// Prefix is prepended to every var-derived label key, e.g. "ansible_",
	// to keep inventory values from shadowing teleport labels of the same
	// name. GroupsKey is already namespaced and isn't prefixed.
	Prefix string
}

func (o Options) groupsKey() string {
	switch {
	case o.GroupsKey == "":
		return GroupsLabelKey
	case strings.EqualFold(o.GroupsKey, "none"):
		return ""
	default:
		return o.GroupsKey
	}
}

func (o Options) varMappings() []VarMapping {
	if o.Vars != nil {
		return o.Vars
	}
	mappings := make([]VarMapping, len(DefaultVarKeys))
	for i, key := range DefaultVarKeys {
		mappings[i] = VarMapping{Var: key, LabelKey: key}
	}
	return mappings
}

// LabelKeys returns the sorted label keys these options can write.
func (o Options) LabelKeys() []string {
	var keys []string
	if gk := o.groupsKey(); gk != "" {
		keys = append(keys, gk)
	}
	for _, vm := range o.varMappings() {
		keys = append(keys, o.Prefix+vm.LabelKey)
	}
	sort.Strings(keys)
	return keys
}

// ToLabels converts the inventory to hostname → label key → value, keyed by
// *inventory* hostname (see Match for reconciling those against tsh hosts).
//
// A host's groups are joined with spaces under the groups key; sorting the
// groups first makes re-imports byte-identical regardless of the order files
// were read in. Vars that are absent, blank, or the MISSING placeholder are
// skipped, and a host left with no labels at all is omitted entirely.
func (inv *Inventory) ToLabels(opts Options) (map[string]map[string]string, error) {
	for _, key := range opts.LabelKeys() {
		if reservedLabelKeys[strings.ToLower(key)] {
			return nil, fmt.Errorf("label key %q collides with the fixed %s column; rename it with -vars <var>:<label-key> or move it aside with -prefix",
				key, strings.ToUpper(key))
		}
	}

	groupsKey := opts.groupsKey()
	varMappings := opts.varMappings()

	result := make(map[string]map[string]string, len(inv.Hosts))
	for name, h := range inv.Hosts {
		hostLabels := make(map[string]string, len(varMappings)+1)
		if groupsKey != "" {
			if groups := h.Groups(); len(groups) > 0 {
				hostLabels[groupsKey] = strings.Join(groups, " ")
			}
		}
		for _, vm := range varMappings {
			value := strings.TrimSpace(h.Vars[vm.Var])
			if value == "" || value == MissingValue {
				continue
			}
			hostLabels[opts.Prefix+vm.LabelKey] = value
		}
		if len(hostLabels) == 0 {
			continue
		}
		result[name] = hostLabels
	}
	return result, nil
}
