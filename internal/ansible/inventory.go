// Package ansible reads ansible inventory files and turns the groups and
// host vars they describe into teash labels. It knows nothing about
// teleport: matching inventory hosts to tsh hosts is done separately (see
// Match), so parsing and conversion stay pure and testable.
package ansible

import "sort"

// Host is one inventory host: the vars declared for it under all.hosts and
// the set of groups it appears in under all.children.
type Host struct {
	Name   string
	Vars   map[string]string
	groups map[string]struct{}
}

func newHost(name string) *Host {
	return &Host{
		Name:   name,
		Vars:   make(map[string]string),
		groups: make(map[string]struct{}),
	}
}

// AddGroup records that the host belongs to the named group. Adding the
// same group twice is a no-op.
func (h *Host) AddGroup(name string) {
	if name == "" {
		return
	}
	if h.groups == nil {
		h.groups = make(map[string]struct{})
	}
	h.groups[name] = struct{}{}
}

// Groups returns the host's group names, sorted and deduped.
func (h *Host) Groups() []string {
	groups := make([]string, 0, len(h.groups))
	for g := range h.groups {
		groups = append(groups, g)
	}
	sort.Strings(groups)
	return groups
}

// Inventory is the union of one or more parsed inventory files. An
// inventory is often spread across several files (per region or
// environment, plus subdirectories that repeat some hosts), so an Inventory
// is built up by merging one file at a time.
type Inventory struct {
	Hosts   map[string]*Host
	Sources []string
}

// NewInventory returns an empty Inventory ready to be merged into.
func NewInventory() *Inventory {
	return &Inventory{Hosts: make(map[string]*Host)}
}

// host returns the named host, creating it if this is the first time it has
// been seen (a host may be introduced by a group before its vars are read,
// or by a later file entirely).
func (inv *Inventory) host(name string) *Host {
	if inv.Hosts == nil {
		inv.Hosts = make(map[string]*Host)
	}
	h, ok := inv.Hosts[name]
	if !ok {
		h = newHost(name)
		inv.Hosts[name] = h
	}
	return h
}

// Merge folds other into inv: group memberships are unioned, and vars are
// merged per key with other's value winning. Sources accumulate so the
// import report can say how many files were read.
func (inv *Inventory) Merge(other *Inventory) {
	if other == nil {
		return
	}
	for name, oh := range other.Hosts {
		h := inv.host(name)
		for k, v := range oh.Vars {
			h.Vars[k] = v
		}
		for g := range oh.groups {
			h.AddGroup(g)
		}
	}
	inv.Sources = append(inv.Sources, other.Sources...)
}

// HostNames returns every host name in the inventory, sorted.
func (inv *Inventory) HostNames() []string {
	names := make([]string, 0, len(inv.Hosts))
	for name := range inv.Hosts {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// Len returns the number of hosts in the inventory.
func (inv *Inventory) Len() int {
	return len(inv.Hosts)
}
