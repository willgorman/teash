package app

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"testing"

	"github.com/willgorman/teash/internal/ansible"
	"github.com/willgorman/teash/internal/cache"
	"github.com/willgorman/teash/internal/filtersets"
	"github.com/willgorman/teash/internal/labels"
	"github.com/willgorman/teash/internal/multiplexer"
	"github.com/willgorman/teash/internal/teleport"
)

func newTestService(t *testing.T) (*Service, *teleport.MockClient) {
	t.Helper()
	fixture, err := os.ReadFile("../../example-data/cluster-a.json")
	if err != nil {
		t.Fatalf("reading fixture: %v", err)
	}

	mock := &teleport.MockClient{
		ListNodesFunc: func(ctx context.Context) (json.RawMessage, error) {
			return json.RawMessage(fixture), nil
		},
		GetStatusFunc: func(ctx context.Context) (*teleport.Status, error) {
			return &teleport.Status{
				Active: &teleport.Profile{
					Cluster:    "test-cluster",
					Username:   "user@example.com",
					ValidUntil: "2099-01-01T00:00:00Z",
					Logins:     []string{"testuser"},
				},
				Profiles: []teleport.Profile{
					{Cluster: "other-cluster"},
				},
			}, nil
		},
	}

	cacheStore := &cache.FileStore{BaseDir: t.TempDir()}
	labelStore := &labels.FileStore{BaseDir: t.TempDir()}
	filterSetStore := &filtersets.FileStore{BaseDir: t.TempDir()}

	svc := NewService(mock, cacheStore, labelStore, filterSetStore)
	return svc, mock
}

func TestService_DetectCluster(t *testing.T) {
	svc, _ := newTestService(t)

	if err := svc.DetectCluster(context.Background()); err != nil {
		t.Fatalf("DetectCluster: %v", err)
	}

	if svc.ActiveCluster() != "test-cluster" {
		t.Errorf("expected 'test-cluster', got %q", svc.ActiveCluster())
	}
	if !svc.IsLoggedIn() {
		t.Error("expected logged in")
	}
}

func TestService_AvailableClusters(t *testing.T) {
	svc, _ := newTestService(t)

	if err := svc.DetectCluster(context.Background()); err != nil {
		t.Fatalf("DetectCluster: %v", err)
	}

	clusters := svc.AvailableClusters()
	if len(clusters) != 2 {
		t.Errorf("expected 2 clusters, got %d: %v", len(clusters), clusters)
	}
}

func TestService_RefreshAndLoadServers(t *testing.T) {
	svc, _ := newTestService(t)
	svc.SetCluster("test-cluster")

	servers, err := svc.RefreshServers(context.Background())
	if err != nil {
		t.Fatalf("RefreshServers: %v", err)
	}
	if len(servers) == 0 {
		t.Fatal("expected servers after refresh")
	}

	// Verify cache was populated
	loaded, err := svc.LoadServers()
	if err != nil {
		t.Fatalf("LoadServers: %v", err)
	}
	if len(loaded) != len(servers) {
		t.Errorf("expected %d servers from cache, got %d", len(servers), len(loaded))
	}
}

func TestService_LoadServers_EmptyCache(t *testing.T) {
	svc, _ := newTestService(t)
	svc.SetCluster("test-cluster")

	servers, err := svc.LoadServers()
	if err != nil {
		t.Fatalf("LoadServers: %v", err)
	}
	if servers != nil {
		t.Errorf("expected nil for empty cache, got %d servers", len(servers))
	}
}

func TestService_SetLabel_MergesWithServers(t *testing.T) {
	svc, _ := newTestService(t)
	svc.SetCluster("test-cluster")

	// Refresh to populate cache
	servers, err := svc.RefreshServers(context.Background())
	if err != nil {
		t.Fatalf("RefreshServers: %v", err)
	}

	hostname := servers[0].Hostname

	// Set a user label
	if err := svc.SetLabel(hostname, "custom-env", "testing"); err != nil {
		t.Fatalf("SetLabel: %v", err)
	}

	// Reload and verify
	loaded, err := svc.LoadServers()
	if err != nil {
		t.Fatalf("LoadServers: %v", err)
	}

	var found bool
	for _, sv := range loaded {
		if sv.Hostname == hostname {
			found = true
			if sv.AllLabels["custom-env"] != "testing" {
				t.Errorf("expected custom-env=testing in AllLabels, got %q", sv.AllLabels["custom-env"])
			}
			if sv.UserLabels["custom-env"] != "testing" {
				t.Errorf("expected custom-env=testing in UserLabels, got %q", sv.UserLabels["custom-env"])
			}
			break
		}
	}
	if !found {
		t.Errorf("server %q not found in loaded servers", hostname)
	}
}

func TestService_DeleteLabel_RestoresTeleportValue(t *testing.T) {
	svc, _ := newTestService(t)
	svc.SetCluster("test-cluster")

	servers, err := svc.RefreshServers(context.Background())
	if err != nil {
		t.Fatalf("RefreshServers: %v", err)
	}
	hostname := servers[0].Hostname
	teleportEnv := servers[0].Server.Labels["env"]
	if teleportEnv == "" {
		t.Fatalf("fixture server %q has no teleport env label", hostname)
	}

	// A user label shadowing teleport's env, plus one of its own.
	if err := svc.SetLabel(hostname, "env", "user-override"); err != nil {
		t.Fatalf("SetLabel: %v", err)
	}
	if err := svc.SetLabel(hostname, "custom-env", "testing"); err != nil {
		t.Fatalf("SetLabel: %v", err)
	}

	if err := svc.DeleteLabel(hostname, "env"); err != nil {
		t.Fatalf("DeleteLabel: %v", err)
	}

	loaded, err := svc.LoadServers()
	if err != nil {
		t.Fatalf("LoadServers: %v", err)
	}
	for _, sv := range loaded {
		if sv.Hostname != hostname {
			continue
		}
		if _, ok := sv.UserLabels["env"]; ok {
			t.Errorf("expected env removed from UserLabels, got %v", sv.UserLabels)
		}
		if sv.AllLabels["env"] != teleportEnv {
			t.Errorf("expected teleport env=%q to show through, got %q", teleportEnv, sv.AllLabels["env"])
		}
		if sv.UserLabels["custom-env"] != "testing" {
			t.Errorf("expected other user labels untouched, got %v", sv.UserLabels)
		}
		return
	}
	t.Errorf("server %q not found in loaded servers", hostname)
}

func TestService_AllLabelKeys(t *testing.T) {
	svc, _ := newTestService(t)
	svc.SetCluster("test-cluster")

	servers, err := svc.RefreshServers(context.Background())
	if err != nil {
		t.Fatalf("RefreshServers: %v", err)
	}

	keys := svc.AllLabelKeys(servers)
	if len(keys) == 0 {
		t.Error("expected label keys")
	}

	// Should include standard metadata labels
	found := make(map[string]bool)
	for _, k := range keys {
		found[k] = true
	}
	for _, expected := range []string{"env", "region"} {
		if !found[expected] {
			t.Errorf("expected key %q in AllLabelKeys", expected)
		}
	}

	// Should be sorted
	for i := 1; i < len(keys); i++ {
		if keys[i] < keys[i-1] {
			t.Errorf("keys not sorted: %q after %q", keys[i], keys[i-1])
		}
	}
}

func TestService_AllLabelKeys_IncludesUserLabels(t *testing.T) {
	svc, _ := newTestService(t)
	svc.SetCluster("test-cluster")

	servers, err := svc.RefreshServers(context.Background())
	if err != nil {
		t.Fatalf("RefreshServers: %v", err)
	}

	if err := svc.SetLabel(servers[0].Hostname, "custom-key", "value"); err != nil {
		t.Fatalf("SetLabel: %v", err)
	}

	// Reload to get user labels
	loaded, err := svc.LoadServers()
	if err != nil {
		t.Fatalf("LoadServers: %v", err)
	}

	keys := svc.AllLabelKeys(loaded)
	found := false
	for _, k := range keys {
		if k == "custom-key" {
			found = true
			break
		}
	}
	if !found {
		t.Error("expected 'custom-key' in AllLabelKeys after SetLabel")
	}
}

func TestService_ImportLabels(t *testing.T) {
	svc, _ := newTestService(t)
	svc.SetCluster("test-cluster")

	data := labels.ImportFile{
		"test-cluster": {
			"server1": {"env": "prod"},
			"server2": {"role": "web"},
		},
	}

	if err := svc.ImportLabels(data); err != nil {
		t.Fatalf("ImportLabels: %v", err)
	}

	exported, err := svc.ExportLabels()
	if err != nil {
		t.Fatalf("ExportLabels: %v", err)
	}

	cl := exported["test-cluster"]
	if cl["server1"]["env"] != "prod" {
		t.Error("server1 env mismatch")
	}
	if cl["server2"]["role"] != "web" {
		t.Error("server2 role mismatch")
	}
}

func TestService_ImportLabels_SingleClusterFallback(t *testing.T) {
	svc, _ := newTestService(t)
	svc.SetCluster("test-cluster")

	// Import with a different cluster name, but only one key
	data := labels.ImportFile{
		"other-name": {
			"server1": {"env": "staging"},
		},
	}

	if err := svc.ImportLabels(data); err != nil {
		t.Fatalf("ImportLabels with single cluster: %v", err)
	}

	exported, err := svc.ExportLabels()
	if err != nil {
		t.Fatalf("ExportLabels: %v", err)
	}

	if exported["test-cluster"]["server1"]["env"] != "staging" {
		t.Error("expected fallback to single cluster data")
	}
}

func TestService_CacheLastUpdated(t *testing.T) {
	svc, _ := newTestService(t)
	svc.SetCluster("test-cluster")

	// Before refresh: zero time
	updated, err := svc.CacheLastUpdated()
	if err != nil {
		t.Fatalf("CacheLastUpdated: %v", err)
	}
	if !updated.IsZero() {
		t.Errorf("expected zero time before refresh, got %v", updated)
	}

	// After refresh: non-zero
	if _, err := svc.RefreshServers(context.Background()); err != nil {
		t.Fatalf("RefreshServers: %v", err)
	}

	updated, err = svc.CacheLastUpdated()
	if err != nil {
		t.Fatalf("CacheLastUpdated: %v", err)
	}
	if updated.IsZero() {
		t.Error("expected non-zero time after refresh")
	}
}

func TestService_DefaultLogin(t *testing.T) {
	svc, _ := newTestService(t)

	if err := svc.DetectCluster(context.Background()); err != nil {
		t.Fatalf("DetectCluster: %v", err)
	}

	if login := svc.DefaultLogin(); login != "testuser" {
		t.Errorf("expected 'testuser', got %q", login)
	}
}

func TestService_SetCluster(t *testing.T) {
	svc, _ := newTestService(t)

	svc.SetCluster("override-cluster")
	if svc.ActiveCluster() != "override-cluster" {
		t.Errorf("expected 'override-cluster', got %q", svc.ActiveCluster())
	}
}

func TestService_Multiplexer(t *testing.T) {
	svc, _ := newTestService(t)
	avail := func(name string, ok bool) *multiplexer.MockClient {
		return &multiplexer.MockClient{NameValue: name, AvailableFunc: func() bool { return ok }}
	}

	svc.SetMultiplexers(avail("tmux", false), avail("rex", false))
	if got := svc.Multiplexer(); got != "" {
		t.Errorf("Multiplexer() = %q, want empty", got)
	}

	svc.SetMultiplexers(avail("tmux", false), avail("rex", true))
	if got := svc.Multiplexer(); got != "rex" {
		t.Errorf("Multiplexer() = %q, want rex", got)
	}

	svc.SetMultiplexers(avail("tmux", true), avail("rex", true))
	if got := svc.Multiplexer(); got != "tmux" {
		t.Errorf("Multiplexer() = %q, want tmux to take priority", got)
	}
}

func TestService_OpenMultiSSHSessions(t *testing.T) {
	svc, mock := newTestService(t)

	// Simulate exec.Command having resolved tsh on teash's PATH.
	mock.SSHCmdFunc = func(host, login string) *exec.Cmd {
		cmd := exec.Command("tsh", "ssh", login+"@"+host)
		cmd.Path, cmd.Err = "/opt/teleport/bin/tsh", nil
		return cmd
	}

	var gotCmds [][]string
	svc.SetMultiplexers(
		&multiplexer.MockClient{
			OpenSSHPanesFunc: func(_ string, cmds [][]string) error {
				t.Fatal("unavailable multiplexer should not be used")
				return nil
			},
		},
		&multiplexer.MockClient{
			AvailableFunc: func() bool { return true },
			OpenSSHPanesFunc: func(_ string, cmds [][]string) error {
				gotCmds = cmds
				return nil
			},
		},
	)

	if err := svc.OpenMultiSSHSessions([]string{"host1", "host2"}, "alice", ""); err != nil {
		t.Fatalf("OpenMultiSSHSessions: %v", err)
	}

	want := [][]string{
		{"/opt/teleport/bin/tsh", "ssh", "alice@host1"},
		{"/opt/teleport/bin/tsh", "ssh", "alice@host2"},
	}
	if !reflect.DeepEqual(gotCmds, want) {
		t.Errorf("commands = %#v, want %#v", gotCmds, want)
	}
}

func TestService_OpenMultiSSHSessions_UnresolvedTshKeepsName(t *testing.T) {
	svc, mock := newTestService(t)

	mock.SSHCmdFunc = func(host, login string) *exec.Cmd {
		return exec.Command("definitely-not-a-real-tsh-binary", "ssh", host)
	}

	var gotCmds [][]string
	svc.SetMultiplexers(&multiplexer.MockClient{
		AvailableFunc: func() bool { return true },
		OpenSSHPanesFunc: func(_ string, cmds [][]string) error {
			gotCmds = cmds
			return nil
		},
	})

	if err := svc.OpenMultiSSHSessions([]string{"host1"}, "", ""); err != nil {
		t.Fatalf("OpenMultiSSHSessions: %v", err)
	}
	if got := gotCmds[0][0]; got != "definitely-not-a-real-tsh-binary" {
		t.Errorf("argv[0] = %q, want the unresolved name", got)
	}
}

func TestService_OpenMultiSSHSessions_PropagatesError(t *testing.T) {
	svc, _ := newTestService(t)

	svc.SetMultiplexers(&multiplexer.MockClient{
		AvailableFunc: func() bool { return true },
		OpenSSHPanesFunc: func(_ string, cmds [][]string) error {
			return errors.New("boom")
		},
	})

	if err := svc.OpenMultiSSHSessions([]string{"host1"}, "", ""); err == nil {
		t.Fatal("expected error")
	}
}

func TestService_OpenMultiSSHSessions_NoMultiplexer(t *testing.T) {
	svc, _ := newTestService(t)
	svc.SetMultiplexers(&multiplexer.MockClient{})

	if err := svc.OpenMultiSSHSessions([]string{"host1", "host2"}, "", ""); err == nil {
		t.Fatal("expected error when no multiplexer is available")
	}
}

// testAnsibleInventory covers the three reconciliation outcomes against
// example-data/cluster-a.json: an exact hostname match, an FQDN that only
// matches on its short name, and a host teleport has never heard of.
const testAnsibleInventory = `_meta: {}
all:
  children:
    prod:
      children:
        app:
          hosts:
            site1-0101-h01-srv: {}
      hosts:
        site1-0101-h01-srv: {}
    storage:
      hosts:
        site1-0102-h07-srv.example.com: {}
        retired01: {}
  hosts:
    site1-0101-h01-srv:
      environment: Staging
      datacenter: MISSING
      region: us-east-1b
    site1-0102-h07-srv.example.com:
      environment: Production
      region: us-east-1a
      role: db
    retired01:
      environment: Lab
`

// newAnsibleTestService returns a service with the cluster-a fixture cached
// and the inventory above parsed.
func newAnsibleTestService(t *testing.T) (*Service, *ansible.Inventory) {
	t.Helper()
	svc, _ := newTestService(t)
	svc.SetCluster("test-cluster")
	if _, err := svc.RefreshServers(context.Background()); err != nil {
		t.Fatalf("RefreshServers: %v", err)
	}

	inv, err := ansible.Parse([]byte(testAnsibleInventory), "hosts.yaml")
	if err != nil {
		t.Fatalf("parsing inventory: %v", err)
	}
	return svc, inv
}

func TestService_ImportAnsibleInventory(t *testing.T) {
	svc, inv := newAnsibleTestService(t)

	report, err := svc.ImportAnsibleInventory(inv, AnsibleImportOptions{})
	if err != nil {
		t.Fatalf("ImportAnsibleInventory: %v", err)
	}

	if report.Matched != 2 {
		t.Errorf("Matched = %d, want 2", report.Matched)
	}
	if report.MatchedByShortName != 1 {
		t.Errorf("MatchedByShortName = %d, want 1", report.MatchedByShortName)
	}
	if report.InventoryHosts != 3 {
		t.Errorf("InventoryHosts = %d, want 3", report.InventoryHosts)
	}
	if !reflect.DeepEqual(report.UnmatchedInventory, []string{"retired01"}) {
		t.Errorf("UnmatchedInventory = %v, want [retired01]", report.UnmatchedInventory)
	}
	if len(report.UnmatchedTSH) != 18 {
		t.Errorf("UnmatchedTSH = %d hosts, want 18 of the 20 fixture hosts", len(report.UnmatchedTSH))
	}

	stored, err := svc.labels.GetAll("test-cluster")
	if err != nil {
		t.Fatalf("GetAll: %v", err)
	}
	if _, ok := stored["retired01"]; ok {
		t.Error("an unmatched inventory host should not be stored")
	}

	want := map[string]string{
		ansible.GroupsLabelKey: "app prod",
		"environment":          "Staging",
		"region":               "us-east-1b",
	}
	if got := stored["site1-0101-h01-srv"]; !reflect.DeepEqual(got, want) {
		t.Errorf("labels for the exact match = %#v, want %#v", got, want)
	}
	// Labels land on the tsh spelling of the short-name match.
	if got := stored["site1-0102-h07-srv"]["role"]; got != "db" {
		t.Errorf("role for the short-name match = %q, want db", got)
	}

	// The imported values show up merged into the server views.
	servers, err := svc.LoadServers()
	if err != nil {
		t.Fatalf("LoadServers: %v", err)
	}
	for _, sv := range servers {
		if sv.Hostname != "site1-0101-h01-srv" {
			continue
		}
		if sv.AllLabels[ansible.GroupsLabelKey] != "app prod" {
			t.Errorf("AllLabels = %#v, want the ansible groups merged in", sv.AllLabels)
		}
		if sv.AllLabels["region"] != "us-east-1b" {
			t.Errorf("region = %q, want the inventory value to win over teleport's", sv.AllLabels["region"])
		}
	}
}

func TestService_ImportAnsibleInventory_ReportsRegionCollision(t *testing.T) {
	svc, inv := newAnsibleTestService(t)

	report, err := svc.ImportAnsibleInventory(inv, AnsibleImportOptions{})
	if err != nil {
		t.Fatalf("ImportAnsibleInventory: %v", err)
	}
	// The fixture's teleport labels carry region: US-WEST on every host.
	want := []string{"site1-0101-h01-srv", "site1-0102-h07-srv"}
	if !reflect.DeepEqual(report.Collisions["region"], want) {
		t.Errorf("Collisions[region] = %v, want %v", report.Collisions["region"], want)
	}
	if !strings.Contains(report.String(), "WARNING: 'region'") {
		t.Errorf("expected the report to warn about region:\n%s", report)
	}

	// A prefix moves the inventory values aside, so nothing is shadowed.
	svc2, inv2 := newAnsibleTestService(t)
	report2, err := svc2.ImportAnsibleInventory(inv2, AnsibleImportOptions{
		Options: ansible.Options{Prefix: "ansible_"},
	})
	if err != nil {
		t.Fatalf("ImportAnsibleInventory: %v", err)
	}
	if len(report2.Collisions) != 0 {
		t.Errorf("Collisions = %v, want none with a prefix", report2.Collisions)
	}
	stored, err := svc2.labels.GetAll("test-cluster")
	if err != nil {
		t.Fatalf("GetAll: %v", err)
	}
	if stored["site1-0101-h01-srv"]["ansible_region"] != "us-east-1b" {
		t.Errorf("expected a prefixed region label, got %#v", stored["site1-0101-h01-srv"])
	}
}

func TestService_ImportAnsibleInventory_DryRunWritesNothing(t *testing.T) {
	svc, inv := newAnsibleTestService(t)

	report, err := svc.ImportAnsibleInventory(inv, AnsibleImportOptions{DryRun: true})
	if err != nil {
		t.Fatalf("ImportAnsibleInventory: %v", err)
	}
	if !report.DryRun || report.Matched != 2 {
		t.Errorf("expected a dry-run report with 2 matches, got %+v", report.MatchStats)
	}

	stored, err := svc.labels.GetAll("test-cluster")
	if err != nil {
		t.Fatalf("GetAll: %v", err)
	}
	if len(stored) != 0 {
		t.Errorf("expected no labels to be written, got %#v", stored)
	}
}

func TestService_ImportAnsibleInventory_NoCachedServers(t *testing.T) {
	svc, _ := newTestService(t)
	svc.SetCluster("test-cluster")

	inv, err := ansible.Parse([]byte(testAnsibleInventory), "hosts.yaml")
	if err != nil {
		t.Fatalf("parsing inventory: %v", err)
	}

	_, err = svc.ImportAnsibleInventory(inv, AnsibleImportOptions{})
	if err == nil {
		t.Fatal("expected an error when no servers are cached")
	}
	if !strings.Contains(err.Error(), "refresh") {
		t.Errorf("error = %v, want it to suggest refreshing the server list", err)
	}
}

func TestService_AllLabelKeys_IncludesAnsibleGroups(t *testing.T) {
	svc, inv := newAnsibleTestService(t)

	if _, err := svc.ImportAnsibleInventory(inv, AnsibleImportOptions{}); err != nil {
		t.Fatalf("ImportAnsibleInventory: %v", err)
	}
	servers, err := svc.LoadServers()
	if err != nil {
		t.Fatalf("LoadServers: %v", err)
	}

	keys := svc.AllLabelKeys(servers)
	found := false
	for _, k := range keys {
		if k == ansible.GroupsLabelKey {
			found = true
		}
	}
	if !found {
		t.Errorf("expected %q among the label keys, got %v", ansible.GroupsLabelKey, keys)
	}
}
