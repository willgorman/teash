package app

import (
	"reflect"
	"testing"

	"github.com/willgorman/teash/internal/ansible"
	"github.com/willgorman/teash/internal/teleport"
)

func serverView(hostname, addr, os string, labels map[string]string) ServerView {
	return ServerView{
		Server: teleport.Server{
			Hostname: hostname,
			Addr:     addr,
			OS:       os,
		},
		AllLabels: labels,
	}
}

func TestFilterServersByText(t *testing.T) {
	servers := []ServerView{
		serverView("web1", "10.0.0.1", "Rocky Linux 9", map[string]string{"environment": "dev"}),
		serverView("db1", "10.0.0.2", "Ubuntu 22.04", map[string]string{"environment": "production"}),
	}

	tests := []struct {
		name      string
		query     string
		wantHosts []string
	}{
		{
			name:      "multi-word query matches across OS and label columns",
			query:     "rocky dev",
			wantHosts: []string{"web1"},
		},
		{
			name:      "fuzzy match skips characters within a single column",
			query:     "Rocky 9",
			wantHosts: []string{"web1"},
		},
		{
			name:      "typo-tolerant fuzzy match",
			query:     "rcky",
			wantHosts: []string{"web1"},
		},
		{
			name:      "existing substring-style single word query still matches",
			query:     "web",
			wantHosts: []string{"web1"},
		},
		{
			name:      "word with no match anywhere excludes the server",
			query:     "rocky nonexistentword",
			wantHosts: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := FilterServersByText(servers, tt.query)
			var gotHosts []string
			for _, sv := range got {
				gotHosts = append(gotHosts, sv.Hostname)
			}
			if len(gotHosts) != len(tt.wantHosts) {
				t.Fatalf("FilterServersByText(%q) = %v, want %v", tt.query, gotHosts, tt.wantHosts)
			}
			for i := range gotHosts {
				if gotHosts[i] != tt.wantHosts[i] {
					t.Fatalf("FilterServersByText(%q) = %v, want %v", tt.query, gotHosts, tt.wantHosts)
				}
			}
		})
	}
}

func TestFilterServers(t *testing.T) {
	servers := []ServerView{
		serverView("web1", "10.0.0.1", "linux", map[string]string{"role": "web"}),
		serverView("web2", "10.0.0.2", "darwin", map[string]string{"role": "web"}),
		serverView("db1", "10.0.0.3", "linux", map[string]string{"role": "database"}),
	}

	tests := []struct {
		name       string
		colFilters []ColumnFilter
		wantHosts  []string
	}{
		{
			name:       "no filters returns all servers",
			colFilters: nil,
			wantHosts:  []string{"web1", "web2", "db1"},
		},
		{
			name: "single column, single value",
			colFilters: []ColumnFilter{
				{Column: ColOS, Values: []string{"linux"}},
			},
			wantHosts: []string{"web1", "db1"},
		},
		{
			name: "single column, multiple values ORed together",
			colFilters: []ColumnFilter{
				{Column: ColOS, Values: []string{"linux", "darwin"}},
			},
			wantHosts: []string{"web1", "web2", "db1"},
		},
		{
			name: "multiple columns ANDed together",
			colFilters: []ColumnFilter{
				{Column: ColOS, Values: []string{"linux", "darwin"}},
				{Column: "role", Values: []string{"web"}},
			},
			wantHosts: []string{"web1", "web2"},
		},
		{
			name: "column with empty Values is ignored",
			colFilters: []ColumnFilter{
				{Column: ColOS, Values: nil},
				{Column: "role", Values: []string{"database"}},
			},
			wantHosts: []string{"db1"},
		},
		{
			name: "no matches returns empty",
			colFilters: []ColumnFilter{
				{Column: ColOS, Values: []string{"windows"}},
			},
			wantHosts: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := FilterServers(servers, tt.colFilters)
			var gotHosts []string
			for _, sv := range got {
				gotHosts = append(gotHosts, sv.Hostname)
			}
			if len(gotHosts) != len(tt.wantHosts) {
				t.Fatalf("FilterServers() = %v, want %v", gotHosts, tt.wantHosts)
			}
			for i := range gotHosts {
				if gotHosts[i] != tt.wantHosts[i] {
					t.Fatalf("FilterServers() = %v, want %v", gotHosts, tt.wantHosts)
				}
			}
		})
	}
}

func TestDistinctColumnValues(t *testing.T) {
	servers := []ServerView{
		serverView("web1", "10.0.0.1", "linux", map[string]string{"role": "web"}),
		serverView("web2", "10.0.0.2", "darwin", map[string]string{"role": "web"}),
		serverView("db1", "10.0.0.3", "linux", map[string]string{}),
	}

	got := DistinctColumnValues(servers, ColOS)
	want := []string{"darwin", "linux"}
	if len(got) != len(want) {
		t.Fatalf("DistinctColumnValues(OS) = %v, want %v", got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("DistinctColumnValues(OS) = %v, want %v", got, want)
		}
	}

	gotRole := DistinctColumnValues(servers, "role")
	wantRole := []string{"web"}
	if len(gotRole) != len(wantRole) || gotRole[0] != wantRole[0] {
		t.Fatalf("DistinctColumnValues(role) = %v, want %v (empty label value from db1 must be excluded)", gotRole, wantRole)
	}
}

func TestDistinctColumnValues_SplitsMultiValueColumn(t *testing.T) {
	servers := []ServerView{
		serverView("web1", "10.0.0.1", "linux", map[string]string{
			ansible.GroupsLabelKey: "app app_east prod",
			"region":               "us-east-1a",
		}),
		serverView("web2", "10.0.0.2", "linux", map[string]string{
			ansible.GroupsLabelKey: "app_west prod",
			"region":               "us-east-1b",
		}),
	}

	// The groups column offers individual group names, not the whole
	// space-joined set each host happens to carry.
	got := DistinctColumnValues(servers, ansible.GroupsLabelKey)
	want := []string{"app", "app_east", "app_west", "prod"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("group values = %v, want %v", got, want)
	}

	// Ordinary label columns keep whole values.
	if got := DistinctColumnValues(servers, "region"); !reflect.DeepEqual(got, []string{"us-east-1a", "us-east-1b"}) {
		t.Errorf("region values = %v, want the whole values", got)
	}
}

func TestFilterServers_AnsibleGroupSubstring(t *testing.T) {
	servers := []ServerView{
		serverView("web1", "10.0.0.1", "linux", map[string]string{ansible.GroupsLabelKey: "app app_east prod"}),
		serverView("web2", "10.0.0.2", "linux", map[string]string{ansible.GroupsLabelKey: "app_west prod"}),
		serverView("db1", "10.0.0.3", "linux", map[string]string{ansible.GroupsLabelKey: "storage"}),
	}

	cases := []struct {
		name      string
		value     string
		wantHosts []string
	}{
		// Substring matching means a group name that prefixes others
		// selects their members too — "app" covers app_*.
		{name: "group prefix selects narrower groups", value: "app", wantHosts: []string{"web1", "web2"}},
		{name: "exact subgroup", value: "app_east", wantHosts: []string{"web1"}},
		{name: "group shared by several hosts", value: "prod", wantHosts: []string{"web1", "web2"}},
		{name: "group on one host", value: "storage", wantHosts: []string{"db1"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := FilterServers(servers, []ColumnFilter{{Column: ansible.GroupsLabelKey, Values: []string{tc.value}}})
			var hosts []string
			for _, sv := range got {
				hosts = append(hosts, sv.Hostname)
			}
			if !reflect.DeepEqual(hosts, tc.wantHosts) {
				t.Errorf("hosts = %v, want %v", hosts, tc.wantHosts)
			}
		})
	}
}
