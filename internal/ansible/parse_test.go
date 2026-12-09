package ansible

import (
	"reflect"
	"strings"
	"testing"
)

// testInventory covers the inventory shapes teash has to cope with: a
// "_meta" sibling key, exactly one "all" group, two levels of children, host
// vars only under all.hosts, and awkward hostnames (an FQDN, and a name
// containing an unquoted colon).
const testInventory = `_meta: {}
all:
  children:
    prod:
      children:
        app:
          hosts:
            app-19-lab: {}
            edge-lb-02:4f3c2a1b: {}
        app_east:
          hosts:
            app-19-lab: {}
      hosts:
        app-19-lab: {}
        edge-lb-02:4f3c2a1b: {}
    storage:
      hosts:
        store01.example.com: {}
  hosts:
    app-19-lab:
      environment: Staging
      ansible_host: 10.0.0.5
      owner: ''
      os: Rocky Linux 9
      datacenter: MISSING
      zone: 007
      region: us-east-1b
      role: api
    edge-lb-02:4f3c2a1b:
      environment: Lab
      role: lb
    store01.example.com:
      environment: Production
      role: db
`

func parseTestInventory(t *testing.T) *Inventory {
	t.Helper()
	inv, err := Parse([]byte(testInventory), "hosts.yaml")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return inv
}

func TestParse_GroupsIncludeTopLevelAndSubgroups(t *testing.T) {
	inv := parseTestInventory(t)

	got := inv.Hosts["app-19-lab"].Groups()
	want := []string{"app", "app_east", "prod"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("groups = %v, want %v", got, want)
	}

	if got := inv.Hosts["store01.example.com"].Groups(); !reflect.DeepEqual(got, []string{"storage"}) {
		t.Errorf("storage host groups = %v, want [storage]", got)
	}

	// all.hosts is not itself a group, so no host picks up an "all" group.
	for name, h := range inv.Hosts {
		for _, g := range h.Groups() {
			if g == "all" {
				t.Errorf("host %s unexpectedly has an 'all' group", name)
			}
		}
	}
}

func TestParse_HostVarsFromAllHostsOnly(t *testing.T) {
	inv := parseTestInventory(t)

	h := inv.Hosts["app-19-lab"]
	checks := map[string]string{
		"environment":  "Staging",
		"region":       "us-east-1b",
		"role":         "api",
		"datacenter":   "MISSING", // sentinel preserved; dropped later by ToLabels
		"zone":         "007",     // verbatim, not resolved to the number 7
		"owner":        "",
		"os":           "Rocky Linux 9",
		"ansible_host": "10.0.0.5",
	}
	for k, want := range checks {
		if got, ok := h.Vars[k]; !ok || got != want {
			t.Errorf("var %q = %q (present=%v), want %q", k, got, ok, want)
		}
	}

	// Group membership alone contributes no vars.
	if inv.Sources[0] != "hosts.yaml" {
		t.Errorf("sources = %v, want [hosts.yaml]", inv.Sources)
	}
}

func TestParse_ColonInHostname(t *testing.T) {
	inv := parseTestInventory(t)

	const name = "edge-lb-02:4f3c2a1b"
	h, ok := inv.Hosts[name]
	if !ok {
		t.Fatalf("host %q missing; got %v", name, inv.HostNames())
	}
	if h.Vars["role"] != "lb" {
		t.Errorf("role = %q, want lb", h.Vars["role"])
	}
	if got := h.Groups(); !reflect.DeepEqual(got, []string{"app", "prod"}) {
		t.Errorf("groups = %v, want [app prod]", got)
	}
}

func TestParse_NoAllGroupIsNotAnInventory(t *testing.T) {
	const labelsFile = `cluster-a:
  server1.example.com:
    environment: production
`
	if _, err := Parse([]byte(labelsFile), "labels.yaml"); err == nil {
		t.Fatal("expected an error for a file with no 'all' group")
	} else if !strings.Contains(err.Error(), "not an ansible inventory") {
		t.Errorf("error = %v, want it to mention it isn't an ansible inventory", err)
	}
}

func TestParse_InvalidYAML(t *testing.T) {
	if _, err := Parse([]byte("all:\n  children:\n   - [unbalanced\n"), "broken.yaml"); err == nil {
		t.Fatal("expected an error for invalid YAML")
	}
}

func TestLooksLikeInventory(t *testing.T) {
	const labelsYAML = `cluster-a:
  server1.example.com:
    environment: production
    role: web
`
	cases := []struct {
		name string
		data string
		want bool
	}{
		{name: "full inventory", data: testInventory, want: true},
		{name: "all with hosts only", data: "all:\n  hosts:\n    web1: {}\n", want: true},
		{name: "all with children only", data: "all:\n  children:\n    web:\n      hosts:\n        web1: {}\n", want: true},
		{name: "teash labels file", data: labelsYAML, want: false},
		{name: "empty all", data: "all: {}\n", want: false},
		{name: "not yaml", data: "\t- [\n", want: false},
		{name: "empty", data: "", want: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := LooksLikeInventory([]byte(tc.data)); got != tc.want {
				t.Errorf("LooksLikeInventory = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestInventory_Merge_UnionsGroupsLastFileWinsVars(t *testing.T) {
	const second = `all:
  children:
    rollout_a:
      hosts:
        app-19-lab: {}
  hosts:
    app-19-lab:
      environment: Production
      team: payments
    new01:
      environment: Lab
`
	inv := parseTestInventory(t)
	other, err := Parse([]byte(second), "rollout_a/hosts.yaml")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	inv.Merge(other)

	h := inv.Hosts["app-19-lab"]
	if got := h.Groups(); !reflect.DeepEqual(got, []string{"app", "app_east", "prod", "rollout_a"}) {
		t.Errorf("groups = %v, want the union of both files", got)
	}
	if h.Vars["environment"] != "Production" {
		t.Errorf("environment = %q, want the later file's value Production", h.Vars["environment"])
	}
	if h.Vars["team"] != "payments" {
		t.Errorf("team = %q, want payments", h.Vars["team"])
	}
	if h.Vars["region"] != "us-east-1b" {
		t.Errorf("region = %q, want the first file's value to survive", h.Vars["region"])
	}
	if _, ok := inv.Hosts["new01"]; !ok {
		t.Error("expected hosts only in the second file to be added")
	}
	if got, want := inv.Sources, []string{"hosts.yaml", "rollout_a/hosts.yaml"}; !reflect.DeepEqual(got, want) {
		t.Errorf("sources = %v, want %v", got, want)
	}
	if inv.Len() != 4 {
		t.Errorf("Len = %d, want 4", inv.Len())
	}
}
