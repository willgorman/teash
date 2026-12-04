package rex

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/willgorman/teash/internal/multiplexer"
)

func TestRexClient_Available(t *testing.T) {
	tests := []struct {
		name        string
		rexBlock    string
		lookPathErr error
		want        bool
	}{
		{
			name:     "not running inside rex",
			rexBlock: "",
			want:     false,
		},
		{
			name:        "inside rex but binary missing",
			rexBlock:    "block:1234",
			lookPathErr: errors.New("not found"),
			want:        false,
		},
		{
			name:     "inside rex with binary present",
			rexBlock: "block:1234",
			want:     true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &RexClient{
				Getenv: func(key string) string {
					if key == "REX_BLOCK" {
						return tt.rexBlock
					}
					return ""
				},
				LookPath: func(string) (string, error) {
					if tt.lookPathErr != nil {
						return "", tt.lookPathErr
					}
					return "/usr/local/bin/rex", nil
				},
			}
			if got := c.Available(); got != tt.want {
				t.Errorf("Available() = %v, want %v", got, tt.want)
			}
		})
	}
}

// shape renders a layout as a compact string so tests can assert the grid
// without spelling out the full JSON: leaves are their label, horizontal
// splits are "(a | b)" and vertical splits are "(a / b)".
func shape(n node) string {
	if n.Block != nil {
		return n.Block.Label
	}
	sep := " | "
	if n.Split.Direction == "vertical" {
		sep = " / "
	}
	return "(" + shape(n.Split.Before) + sep + shape(n.Split.After) + ")"
}

func TestLayout(t *testing.T) {
	cmd := func(h string) []string { return []string{"tsh", "ssh", h} }

	tests := []struct {
		name string
		cmds [][]string
		want string
	}{
		{name: "one", cmds: [][]string{cmd("h1")}, want: "h1"},
		{name: "two side by side", cmds: [][]string{cmd("h1"), cmd("h2")}, want: "(h1 | h2)"},
		{name: "three", cmds: [][]string{cmd("h1"), cmd("h2"), cmd("h3")}, want: "((h1 | h2) / h3)"},
		{name: "four grid", cmds: [][]string{cmd("h1"), cmd("h2"), cmd("h3"), cmd("h4")}, want: "((h1 | h2) / (h3 | h4))"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := shape(layout(tt.cmds, nil)); got != tt.want {
				t.Errorf("layout() = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestInheritedEnv(t *testing.T) {
	got := InheritedEnv([]string{
		"PATH=/usr/bin:/bin",
		"SSH_AUTH_SOCK=/tmp/agent.sock",
		"TELEPORT_TLS_ROUTING_CONN_UPGRADE=true",
		"TSH_HOME=/x",
		"TELEPORT_EMPTY=",
		"HOME=/Users/me",
		"GITHUB_TOKEN=secret",
		"MYPATH=nope",
	})
	want := map[string]string{
		"PATH":                              "/usr/bin:/bin",
		"SSH_AUTH_SOCK":                     "/tmp/agent.sock",
		"TELEPORT_TLS_ROUTING_CONN_UPGRADE": "true",
		"TSH_HOME":                          "/x",
		"TELEPORT_EMPTY":                    "",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("InheritedEnv() = %#v, want %#v", got, want)
	}
}

func TestLayout_TruncatesLongLabels(t *testing.T) {
	long := strings.Repeat("h", 200)
	n := layout([][]string{{"tsh", "ssh", long}}, nil)
	if got := len(n.Block.Label); got != maxLabelLen {
		t.Errorf("label length = %d, want %d", got, maxLabelLen)
	}
	if got := n.Block.Options.Command[2]; got != long {
		t.Error("command must not be truncated")
	}
}

func TestWindowLabel(t *testing.T) {
	ssh := func(target string) []string { return []string{"/opt/tsh", "ssh", target} }
	long := func(prefix string) string { return prefix + "." + strings.Repeat("x", 60) + ".example.com" }

	tests := []struct {
		name string
		cmds [][]string
		want string
	}{
		{name: "none", want: ""},
		{
			name: "short names, login stripped",
			cmds: [][]string{ssh("alice@web1.prod.example.com"), ssh("web2.prod.example.com"), ssh("db1")},
			want: "web1, web2, db1",
		},
		{
			name: "colliding short names keep full names",
			cmds: [][]string{ssh("web1.eu.example.com"), ssh("web1.us.example.com")},
			want: "web1.eu.example.com, web1.us.example.com",
		},
		{
			// Short names collide, so full ~76-char names are used and only
			// the first fits alongside a "+N" summary.
			name: "overflow summarized",
			cmds: [][]string{ssh(long("a")), ssh(long("a") + ".b"), ssh(long("a") + ".c")},
			want: long("a") + ", +2",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := WindowLabel(tt.cmds)
			if got != tt.want {
				t.Errorf("WindowLabel() = %q, want %q", got, tt.want)
			}
			if n := len([]rune(got)); n > maxWindowLabelLen {
				t.Errorf("label is %d runes, over rex's %d limit", n, maxWindowLabelLen)
			}
		})
	}
}

func TestWindowLabel_TruncatesSingleOversizedHost(t *testing.T) {
	host := strings.Repeat("h", 300)
	got := WindowLabel([][]string{{"tsh", "ssh", host}, {"tsh", "ssh", "x" + host}})
	if n := len([]rune(got)); n != maxWindowLabelLen {
		t.Errorf("label is %d runes, want exactly %d", n, maxWindowLabelLen)
	}
	if !strings.HasSuffix(got, "…, +1") {
		t.Errorf("label = %q, want it to end with the truncation mark and +1", got)
	}
}

func TestNewWindowArgs(t *testing.T) {
	if args, err := NewWindowArgs("block:1", "w", nil, nil); err != nil || args != nil {
		t.Fatalf("NewWindowArgs(nil) = %v, %v; want nil, nil", args, err)
	}

	args, err := NewWindowArgs("block:1", "w", [][]string{{"tsh", "ssh", "alice@h1"}}, map[string]string{"TELEPORT_X": "1"})
	if err != nil {
		t.Fatalf("NewWindowArgs: %v", err)
	}
	wantPrefix := []string{"api", "call", "-s", "block:1", "session.new_window"}
	if len(args) != len(wantPrefix)+1 || !reflect.DeepEqual(args[:len(wantPrefix)], wantPrefix) {
		t.Fatalf("args = %#v, want prefix %#v plus payload", args, wantPrefix)
	}

	var payload map[string]any
	if err := json.Unmarshal([]byte(args[len(args)-1]), &payload); err != nil {
		t.Fatalf("payload is not JSON: %v", err)
	}
	want := map[string]any{
		"focus":        true,
		"window_label": "w",
		"layout": map[string]any{
			"block": map[string]any{
				"flavor": "com.superlogical.terminal.shell",
				"label":  "alice@h1",
				"options": map[string]any{
					"shell":   "none",
					"command": []any{"tsh", "ssh", "alice@h1"},
					"env":     map[string]any{"TELEPORT_X": "1"},
					"exit":    map[string]any{"quick_exit_threshold_ms": float64(failureHoldMs)},
				},
			},
		},
	}
	if !reflect.DeepEqual(payload, want) {
		t.Errorf("payload = %#v, want %#v", payload, want)
	}
}

// fakeRex answers the rex invocations OpenSSHPanes makes and records every
// call. selectErr, if set, is returned for app tab-switch requests.
type fakeRex struct {
	calls     [][]string
	clients   string
	selectErr error
	createErr error
}

func (f *fakeRex) run(path string, args ...string) ([]byte, error) {
	f.calls = append(f.calls, append([]string{path}, args...))
	switch {
	case len(args) > 4 && args[4] == "session.new_window":
		if f.createErr != nil {
			return nil, f.createErr
		}
		return []byte(`{"window_id":"window:new","block_ids":["block:1"],"revision":1}`), nil
	case args[0] == "session" && args[1] == "inspect":
		return []byte(`{"session_id":"session:s"}`), nil
	case args[0] == "client" && args[1] == "ls":
		return []byte(f.clients), nil
	case args[0] == "-C":
		return nil, f.selectErr
	}
	return nil, errors.New("unexpected rex call")
}

const oneAppClient = `{"clients":[
	{"client_id":"client:cli","info":{"kind":"cli"}},
	{"client_id":"client:app","info":{"kind":"app"}}
]}`

func TestRexClient_OpenSSHPanes_RunsExpectedCommands(t *testing.T) {
	f := &fakeRex{clients: oneAppClient}
	c := &RexClient{
		Getenv: func(key string) string {
			if key == "REX_BLOCK" {
				return "block:abc"
			}
			return ""
		},
		Environ: func() []string {
			return []string{"PATH=/bin", "TELEPORT_TLS_ROUTING_CONN_UPGRADE=true", "SECRET_TOKEN=x"}
		},
		Run: f.run,
	}

	cmds := [][]string{{"/opt/tsh", "ssh", "h1"}, {"/opt/tsh", "ssh", "h2"}}
	if err := c.OpenSSHPanes("", cmds); err != nil {
		t.Fatalf("OpenSSHPanes: %v", err)
	}

	wantEnv := map[string]string{"PATH": "/bin", "TELEPORT_TLS_ROUTING_CONN_UPGRADE": "true"}
	createArgs, _ := NewWindowArgs("block:abc", "h1, h2", cmds, wantEnv)
	want := [][]string{
		append([]string{"rex"}, createArgs...),
		{"rex", "session", "inspect", "block:abc", "--json"},
		{"rex", "client", "ls", "-s", "block:abc", "--json"},
		append([]string{"rex"}, SelectWindowArgs("client:app", "session:s", "window:new")...),
	}
	if !reflect.DeepEqual(f.calls, want) {
		t.Errorf("commands run = %#v, want %#v", f.calls, want)
	}
}

func TestRexClient_OpenSSHPanes_TitleNamesTab(t *testing.T) {
	cmds := [][]string{{"tsh", "ssh", "h1"}, {"tsh", "ssh", "h2"}}
	tests := []struct {
		name, title, want string
	}{
		{name: "no title uses hosts", title: "", want: "h1, h2"},
		{name: "title used", title: "prod web", want: "prod web"},
		{name: "long title truncated", title: strings.Repeat("t", 200), want: strings.Repeat("t", maxWindowLabelLen-1) + "…"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeRex{clients: oneAppClient}
			c := &RexClient{Run: f.run}
			if err := c.OpenSSHPanes(tt.title, cmds); err != nil {
				t.Fatalf("OpenSSHPanes: %v", err)
			}
			var payload struct {
				WindowLabel string `json:"window_label"`
			}
			create := f.calls[0]
			if err := json.Unmarshal([]byte(create[len(create)-1]), &payload); err != nil {
				t.Fatalf("payload: %v", err)
			}
			if payload.WindowLabel != tt.want {
				t.Errorf("window_label = %q, want %q", payload.WindowLabel, tt.want)
			}
		})
	}
}

func TestRexClient_OpenSSHPanes_SwitchRefused(t *testing.T) {
	f := &fakeRex{clients: oneAppClient, selectErr: errors.New("Rex.app is not accepting actions")}
	c := &RexClient{Run: f.run}

	err := c.OpenSSHPanes("", [][]string{{"tsh", "ssh", "h1"}, {"tsh", "ssh", "h2"}})
	var switchErr *multiplexer.SwitchError
	if !errors.As(err, &switchErr) {
		t.Fatalf("expected *multiplexer.SwitchError, got %v", err)
	}
	if switchErr.Reason != "Rex.app is not accepting actions" {
		t.Errorf("Reason = %q", switchErr.Reason)
	}
}

func TestRexClient_OpenSSHPanes_NoAppClients(t *testing.T) {
	f := &fakeRex{clients: `{"clients":[{"client_id":"client:cli","info":{"kind":"cli"}}]}`}
	c := &RexClient{Run: f.run}

	if err := c.OpenSSHPanes("", [][]string{{"tsh", "ssh", "h1"}}); err != nil {
		t.Fatalf("expected no error when no app is attached, got %v", err)
	}
}

func TestRexClient_OpenSSHPanes_CapsAtMaxPanes(t *testing.T) {
	f := &fakeRex{clients: oneAppClient}
	c := &RexClient{Run: f.run}

	cmds := make([][]string, 0, 6)
	for range 6 {
		cmds = append(cmds, []string{"tsh", "ssh", "h"})
	}
	if err := c.OpenSSHPanes("", cmds); err != nil {
		t.Fatalf("OpenSSHPanes: %v", err)
	}

	var payload struct {
		Layout node `json:"layout"`
	}
	create := f.calls[0]
	if err := json.Unmarshal([]byte(create[len(create)-1]), &payload); err != nil {
		t.Fatalf("payload: %v", err)
	}

	count := 0
	var walk func(n node)
	walk = func(n node) {
		if n.Block != nil {
			count++
			return
		}
		walk(n.Split.Before)
		walk(n.Split.After)
	}
	walk(payload.Layout)
	if count != multiplexer.MaxPanes {
		t.Errorf("layout has %d panes, want %d", count, multiplexer.MaxPanes)
	}
}

func TestRexClient_OpenSSHPanes_PropagatesCreateError(t *testing.T) {
	f := &fakeRex{createErr: errors.New("boom")}
	c := &RexClient{Run: f.run}

	err := c.OpenSSHPanes("", [][]string{{"tsh", "ssh", "h1"}})
	if err == nil {
		t.Fatal("expected error")
	}
	var switchErr *multiplexer.SwitchError
	if errors.As(err, &switchErr) {
		t.Fatal("a failure to create the panes must not be reported as a SwitchError")
	}
}
