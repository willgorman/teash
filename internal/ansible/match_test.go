package ansible

import (
	"reflect"
	"strings"
	"testing"
)

func labelsFor(hosts ...string) map[string]map[string]string {
	out := make(map[string]map[string]string, len(hosts))
	for _, h := range hosts {
		out[h] = map[string]string{GroupsLabelKey: "prod", "source_host": h}
	}
	return out
}

func TestMatch_ExactCaseInsensitive(t *testing.T) {
	inv := labelsFor("SITE1-0101-H01-SRV", "site1-0102-h07-srv")

	got, stats := Match(inv, []string{"site1-0101-h01-srv", "site1-0102-h07-srv"})

	if stats.Matched != 2 {
		t.Errorf("Matched = %d, want 2", stats.Matched)
	}
	if stats.MatchedByShortName != 0 {
		t.Errorf("MatchedByShortName = %d, want 0", stats.MatchedByShortName)
	}
	// Results are keyed by the tsh spelling, not the inventory spelling.
	if got["site1-0101-h01-srv"]["source_host"] != "SITE1-0101-H01-SRV" {
		t.Errorf("expected labels re-keyed to the tsh hostname, got %#v", got)
	}
	if len(stats.UnmatchedInventory) != 0 || len(stats.UnmatchedTSH) != 0 {
		t.Errorf("expected nothing unmatched, got %+v", stats)
	}
}

func TestMatch_ShortNameFallback(t *testing.T) {
	inv := labelsFor("site1-0101-h01-srv.example.com")

	got, stats := Match(inv, []string{"site1-0101-h01-srv"})

	if stats.Matched != 1 || stats.MatchedByShortName != 1 {
		t.Errorf("Matched=%d MatchedByShortName=%d, want 1 and 1", stats.Matched, stats.MatchedByShortName)
	}
	if _, ok := got["site1-0101-h01-srv"]; !ok {
		t.Errorf("expected the FQDN inventory host to match the short tsh host, got %#v", got)
	}
}

func TestMatch_ExactWinsOverShortName(t *testing.T) {
	// Both inventory hosts reduce to the same short name; only the exact
	// one may claim the tsh host.
	inv := labelsFor("web1", "web1.example.com")

	got, stats := Match(inv, []string{"web1"})

	if stats.Matched != 1 {
		t.Fatalf("Matched = %d, want 1", stats.Matched)
	}
	if got["web1"]["source_host"] != "web1" {
		t.Errorf("expected the exact match to win, got %#v", got["web1"])
	}
	if len(stats.Ambiguous) != 1 {
		t.Fatalf("Ambiguous = %v, want one entry", stats.Ambiguous)
	}
	if !strings.Contains(stats.Ambiguous[0], "web1.example.com") {
		t.Errorf("Ambiguous entry %q should name the losing inventory host", stats.Ambiguous[0])
	}
	// The two hosts' labels must never be blended together.
	if len(got["web1"]) != 2 {
		t.Errorf("expected only the exact host's labels, got %#v", got["web1"])
	}
}

func TestMatch_UnmatchedBothDirections(t *testing.T) {
	inv := labelsFor("web1", "only-in-inventory")

	_, stats := Match(inv, []string{"web1", "only-in-tsh"})

	if !reflect.DeepEqual(stats.UnmatchedInventory, []string{"only-in-inventory"}) {
		t.Errorf("UnmatchedInventory = %v, want [only-in-inventory]", stats.UnmatchedInventory)
	}
	if !reflect.DeepEqual(stats.UnmatchedTSH, []string{"only-in-tsh"}) {
		t.Errorf("UnmatchedTSH = %v, want [only-in-tsh]", stats.UnmatchedTSH)
	}
}

func TestMatch_NoDotNoFallback(t *testing.T) {
	// "web1-extra" shares no dot-prefix with "web1", so the short-name pass
	// must not invent a match.
	inv := labelsFor("web1-extra")

	got, stats := Match(inv, []string{"web1"})

	if stats.Matched != 0 {
		t.Errorf("Matched = %d, want 0 (got %#v)", stats.Matched, got)
	}
	if !reflect.DeepEqual(stats.UnmatchedInventory, []string{"web1-extra"}) {
		t.Errorf("UnmatchedInventory = %v, want [web1-extra]", stats.UnmatchedInventory)
	}
}

func TestMatch_Deterministic(t *testing.T) {
	inv := labelsFor("web1", "web1.example.com", "db1.example.com", "only-in-inventory", "Web2")
	tsh := []string{"web1", "db1", "web2", "only-in-tsh", "other"}

	report := func() string {
		_, stats := Match(inv, tsh)
		return Report{
			Sources:        []string{"a/hosts.yaml", "b/hosts.yaml"},
			InventoryHosts: len(inv),
			LabelKeys:      []string{GroupsLabelKey, "region"},
			MatchStats:     stats,
			Collisions:     map[string][]string{"region": {"web1", "db1"}},
		}.String()
	}

	first := report()
	if first != report() {
		t.Error("expected identical output across runs")
	}
	if !strings.Contains(first, "Matched: 3 (1 via short name)") {
		t.Errorf("unexpected report:\n%s", first)
	}
	if !strings.Contains(first, "WARNING: 'region' already exists") {
		t.Errorf("expected a collision warning:\n%s", first)
	}
}

func TestReport_DetailLimit(t *testing.T) {
	inv := labelsFor("a1", "a2", "a3")
	_, stats := Match(inv, []string{"z1"})

	r := Report{InventoryHosts: 3, MatchStats: stats}

	capped := r.Detail(2)
	if !strings.Contains(capped, "... and 1 more") {
		t.Errorf("expected the host list to be capped:\n%s", capped)
	}

	full := r.Detail(0)
	if strings.Contains(full, "more") {
		t.Errorf("expected limit <= 0 to list every host:\n%s", full)
	}
	for _, host := range []string{"a1", "a2", "a3"} {
		if !strings.Contains(full, host) {
			t.Errorf("expected %s in the full listing:\n%s", host, full)
		}
	}
}

func TestReport_Summary(t *testing.T) {
	r := Report{InventoryHosts: 10, MatchStats: MatchStats{Matched: 7, UnmatchedTSH: []string{"a", "b"}}}
	if got, want := r.Summary(), "Imported 7/10 inventory hosts matched, 2 unmatched tsh hosts"; got != want {
		t.Errorf("Summary = %q, want %q", got, want)
	}

	r.DryRun = true
	if !strings.HasPrefix(r.Summary(), "Dry run:") {
		t.Errorf("expected a dry-run summary, got %q", r.Summary())
	}
	if !strings.Contains(r.Detail(1), "DRY RUN") {
		t.Error("expected the detail report to call out a dry run")
	}
}
