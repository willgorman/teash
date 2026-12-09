package ansible

import (
	"reflect"
	"strings"
	"testing"
)

func TestToLabels_DefaultVarSet(t *testing.T) {
	inv := parseTestInventory(t)

	got, err := inv.ToLabels(Options{})
	if err != nil {
		t.Fatalf("ToLabels: %v", err)
	}

	host := got["app-19-lab"]
	want := map[string]string{
		GroupsLabelKey: "app app_east prod",
		"environment":  "Staging",
		"zone":         "007",
		"region":       "us-east-1b",
		"role":         "api",
	}
	if !reflect.DeepEqual(host, want) {
		t.Errorf("labels = %#v, want %#v", host, want)
	}
	// datacenter was MISSING, owner was empty, and os/ansible_host aren't
	// in the default var set because they duplicate fixed table columns.
	for _, key := range []string{"datacenter", "owner", "os", "ansible_host"} {
		if _, ok := host[key]; ok {
			t.Errorf("did not expect label %q", key)
		}
	}
}

func TestToLabels_GroupsJoinedSorted(t *testing.T) {
	inv := parseTestInventory(t)

	got, err := inv.ToLabels(Options{})
	if err != nil {
		t.Fatalf("ToLabels: %v", err)
	}

	if v := got["app-19-lab"][GroupsLabelKey]; v != "app app_east prod" {
		t.Errorf("groups label = %q, want %q", v, "app app_east prod")
	}
	if v := got["edge-lb-02:4f3c2a1b"][GroupsLabelKey]; v != "app prod" {
		t.Errorf("groups label = %q, want %q", v, "app prod")
	}
}

func TestToLabels_HostWithNoLabelsOmitted(t *testing.T) {
	const noUsableLabels = `all:
  hosts:
    bare01:
      datacenter: MISSING
      owner: ''
      os: Rocky Linux 9
`
	inv, err := Parse([]byte(noUsableLabels), "hosts.yaml")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	got, err := inv.ToLabels(Options{})
	if err != nil {
		t.Fatalf("ToLabels: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("expected a host with no usable labels to be omitted, got %#v", got)
	}
}

func TestToLabels_CustomVarsAndRename(t *testing.T) {
	inv := parseTestInventory(t)

	vars, err := ParseVarSpecs("region:ansible_region,role")
	if err != nil {
		t.Fatalf("ParseVarSpecs: %v", err)
	}
	got, err := inv.ToLabels(Options{Vars: vars})
	if err != nil {
		t.Fatalf("ToLabels: %v", err)
	}

	want := map[string]string{
		GroupsLabelKey:   "app app_east prod",
		"ansible_region": "us-east-1b",
		"role":           "api",
	}
	if !reflect.DeepEqual(got["app-19-lab"], want) {
		t.Errorf("labels = %#v, want %#v", got["app-19-lab"], want)
	}
}

func TestToLabels_Prefix(t *testing.T) {
	inv := parseTestInventory(t)

	got, err := inv.ToLabels(Options{Prefix: "ansible_"})
	if err != nil {
		t.Fatalf("ToLabels: %v", err)
	}

	host := got["app-19-lab"]
	if host["ansible_region"] != "us-east-1b" {
		t.Errorf("ansible_region = %q, want us-east-1b", host["ansible_region"])
	}
	if _, ok := host["region"]; ok {
		t.Error("did not expect an unprefixed region label")
	}
	// The groups key is already namespaced, so the prefix doesn't apply.
	if _, ok := host[GroupsLabelKey]; !ok {
		t.Errorf("expected %q to be unaffected by the prefix, got %#v", GroupsLabelKey, host)
	}
}

func TestToLabels_GroupsKeyNone(t *testing.T) {
	inv := parseTestInventory(t)

	got, err := inv.ToLabels(Options{GroupsKey: "none"})
	if err != nil {
		t.Fatalf("ToLabels: %v", err)
	}
	for host, lbls := range got {
		if _, ok := lbls[GroupsLabelKey]; ok {
			t.Errorf("host %s still has a groups label", host)
		}
	}
	if got["app-19-lab"]["region"] != "us-east-1b" {
		t.Error("expected var labels to still be imported")
	}

	// A custom groups key is used verbatim.
	got, err = inv.ToLabels(Options{GroupsKey: "ans_grp"})
	if err != nil {
		t.Fatalf("ToLabels: %v", err)
	}
	if got["app-19-lab"]["ans_grp"] != "app app_east prod" {
		t.Errorf("custom groups key not used: %#v", got["app-19-lab"])
	}
}

func TestToLabels_RejectsReservedKey(t *testing.T) {
	inv := parseTestInventory(t)

	vars, err := ParseVarSpecs("role:os")
	if err != nil {
		t.Fatalf("ParseVarSpecs: %v", err)
	}
	if _, err := inv.ToLabels(Options{Vars: vars}); err == nil {
		t.Fatal("expected an error for a label key colliding with the OS column")
	} else if !strings.Contains(err.Error(), "os") {
		t.Errorf("error = %v, want it to name the offending key", err)
	}

	if _, err := inv.ToLabels(Options{GroupsKey: "hostname"}); err == nil {
		t.Fatal("expected an error for a groups key colliding with the hostname column")
	}
}

func TestParseVarSpecs(t *testing.T) {
	cases := []struct {
		name    string
		spec    string
		want    []VarMapping
		wantErr bool
	}{
		{name: "empty means defaults", spec: "", want: nil},
		{name: "whitespace means defaults", spec: "   ", want: nil},
		{name: "none means no var labels", spec: "none", want: []VarMapping{}},
		{name: "none is case insensitive", spec: "None", want: []VarMapping{}},
		{
			name: "plain list",
			spec: "region,environment",
			want: []VarMapping{{Var: "region", LabelKey: "region"}, {Var: "environment", LabelKey: "environment"}},
		},
		{
			name: "rename and trim",
			spec: " region : ansible_region , team ",
			want: []VarMapping{{Var: "region", LabelKey: "ansible_region"}, {Var: "team", LabelKey: "team"}},
		},
		{name: "empty label key", spec: "region:", wantErr: true},
		{name: "empty var name", spec: ":region", wantErr: true},
		{name: "only separators", spec: ",,", wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseVarSpecs(tc.spec)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected an error, got %#v", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseVarSpecs: %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %#v, want %#v", got, tc.want)
			}
			// nil and empty are distinct: nil means "defaults".
			if (got == nil) != (tc.want == nil) {
				t.Errorf("nil-ness mismatch: got %v, want %v", got == nil, tc.want == nil)
			}
		})
	}
}
