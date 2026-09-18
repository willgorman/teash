package ansible

import (
	"fmt"
	"sort"
	"strings"
)

// MatchStats records how an inventory reconciled against the tsh host list.
type MatchStats struct {
	Matched            int
	MatchedByShortName int
	UnmatchedInventory []string
	UnmatchedTSH       []string
	Ambiguous          []string
}

// matchStrategy derives the lookup key for an inventory host name. Returning
// "" means the strategy doesn't apply to that name and it should be left for
// a later strategy.
type matchStrategy struct {
	name string
	// fallback strategies are inexact, and their hits are counted
	// separately so the report can say how many hosts matched loosely.
	fallback bool
	key      func(inventoryName string) string
}

// matchStrategies run in order; the first one to claim a tsh host wins, so
// exact matches always beat fallbacks no matter what order the inventory
// names happen to be in.
var matchStrategies = []matchStrategy{
	{
		name: "exact",
		key:  strings.ToLower,
	},
	{
		name:     "short name",
		fallback: true,
		key: func(name string) string {
			short, _, found := strings.Cut(name, ".")
			if !found {
				return ""
			}
			return strings.ToLower(short)
		},
	},
}

// Match re-keys labels from inventory hostnames to tsh hostnames. Inventory
// names don't always equal tsh names — most are short, some are FQDNs — so
// an exact (case-insensitive) pass runs first, then a pass comparing only
// the part before the first dot.
//
// A fallback match onto a tsh host some other inventory host already claimed
// is recorded as ambiguous and dropped rather than merged, so two inventory
// hosts are never blended into one set of labels. Match performs no IO and
// is deterministic: identical inputs always produce identical output and
// identically ordered stats.
func Match(byInventoryHost map[string]map[string]string, tshHostnames []string) (map[string]map[string]string, MatchStats) {
	sortedTSH := append([]string(nil), tshHostnames...)
	sort.Strings(sortedTSH)

	index := make(map[string]string, len(sortedTSH))
	for _, name := range sortedTSH {
		lower := strings.ToLower(name)
		if _, exists := index[lower]; !exists {
			index[lower] = name
		}
	}

	remaining := make([]string, 0, len(byInventoryHost))
	for name := range byInventoryHost {
		remaining = append(remaining, name)
	}
	sort.Strings(remaining)

	var stats MatchStats
	result := make(map[string]map[string]string, len(byInventoryHost))
	claimedBy := make(map[string]string, len(byInventoryHost)) // tsh host → inventory host

	for _, strategy := range matchStrategies {
		var leftover []string
		for _, name := range remaining {
			key := strategy.key(name)
			if key == "" {
				leftover = append(leftover, name)
				continue
			}
			tshName, ok := index[key]
			if !ok {
				leftover = append(leftover, name)
				continue
			}
			if prev, claimed := claimedBy[tshName]; claimed {
				stats.Ambiguous = append(stats.Ambiguous,
					fmt.Sprintf("%s → %s (already matched by %s)", name, tshName, prev))
				continue
			}
			claimedBy[tshName] = name
			result[tshName] = byInventoryHost[name]
			stats.Matched++
			if strategy.fallback {
				stats.MatchedByShortName++
			}
		}
		remaining = leftover
	}

	stats.UnmatchedInventory = remaining
	for _, name := range sortedTSH {
		if _, ok := claimedBy[name]; !ok {
			stats.UnmatchedTSH = append(stats.UnmatchedTSH, name)
		}
	}

	return result, stats
}

// Report describes one inventory import, for printing to a terminal or into
// the TUI's summary overlay.
type Report struct {
	Sources        []string
	InventoryHosts int
	LabelKeys      []string
	MatchStats
	// Collisions maps a label key to the tsh hosts that already carried a
	// *different* teleport value for it, i.e. where the inventory value now
	// shadows one that came from teleport.
	Collisions map[string][]string
	DryRun     bool
}

// Summary renders the one-line form used in the TUI status bar.
func (r Report) Summary() string {
	prefix := "Imported"
	if r.DryRun {
		prefix = "Dry run:"
	}
	return fmt.Sprintf("%s %d/%d inventory hosts matched, %d unmatched tsh hosts",
		prefix, r.Matched, r.InventoryHosts, len(r.UnmatchedTSH))
}

// String renders the multi-line report with host lists capped at 10 entries.
func (r Report) String() string {
	return r.Detail(10)
}

// Detail renders the multi-line report, listing at most limit hostnames per
// unmatched list. A limit of zero or less lists every hostname.
func (r Report) Detail(limit int) string {
	var b strings.Builder

	if r.DryRun {
		b.WriteString("DRY RUN: no labels were written\n")
	}
	fmt.Fprintf(&b, "Files read: %d\n", len(r.Sources))
	fmt.Fprintf(&b, "Inventory hosts: %d\n", r.InventoryHosts)
	if r.MatchedByShortName > 0 {
		fmt.Fprintf(&b, "Matched: %d (%d via short name)\n", r.Matched, r.MatchedByShortName)
	} else {
		fmt.Fprintf(&b, "Matched: %d\n", r.Matched)
	}

	fmt.Fprintf(&b, "Inventory hosts with no tsh match: %d\n", len(r.UnmatchedInventory))
	writeHostList(&b, r.UnmatchedInventory, limit)
	fmt.Fprintf(&b, "tsh hosts with no inventory entry: %d\n", len(r.UnmatchedTSH))
	writeHostList(&b, r.UnmatchedTSH, limit)

	if len(r.Ambiguous) > 0 {
		fmt.Fprintf(&b, "Ambiguous short-name matches (skipped): %d\n", len(r.Ambiguous))
		writeHostList(&b, r.Ambiguous, limit)
	}

	if len(r.LabelKeys) > 0 {
		fmt.Fprintf(&b, "Label keys written: %s\n", strings.Join(r.LabelKeys, ", "))
	}

	for _, key := range sortedKeys(r.Collisions) {
		fmt.Fprintf(&b, "WARNING: '%s' already exists as a teleport label on %d matched hosts; the\n", key, len(r.Collisions[key]))
		b.WriteString("         inventory value now wins in the table and in filters. Re-run with\n")
		fmt.Fprintf(&b, "         -vars %s:ansible_%s (or -prefix ansible_) to keep both.\n", key, key)
	}

	return b.String()
}

func writeHostList(b *strings.Builder, hosts []string, limit int) {
	shown := hosts
	if limit > 0 && len(shown) > limit {
		shown = shown[:limit]
	}
	for _, h := range shown {
		fmt.Fprintf(b, "  %s\n", h)
	}
	if len(shown) < len(hosts) {
		fmt.Fprintf(b, "  ... and %d more\n", len(hosts)-len(shown))
	}
}

func sortedKeys(m map[string][]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
