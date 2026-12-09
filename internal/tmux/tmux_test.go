package tmux

import (
	"errors"
	"reflect"
	"testing"

	"github.com/willgorman/teash/internal/multiplexer"
)

func TestTmuxClient_Available(t *testing.T) {
	tests := []struct {
		name        string
		tmuxEnv     string
		lookPathErr error
		want        bool
	}{
		{
			name:    "not running inside tmux",
			tmuxEnv: "",
			want:    false,
		},
		{
			name:        "inside tmux but binary missing",
			tmuxEnv:     "/tmp/tmux-1/default,123,0",
			lookPathErr: errors.New("not found"),
			want:        false,
		},
		{
			name:    "inside tmux with binary present",
			tmuxEnv: "/tmp/tmux-1/default,123,0",
			want:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &TmuxClient{
				Getenv: func(key string) string {
					if key == "TMUX" {
						return tt.tmuxEnv
					}
					return ""
				},
				LookPath: func(string) (string, error) {
					if tt.lookPathErr != nil {
						return "", tt.lookPathErr
					}
					return "/usr/bin/tmux", nil
				},
			}
			if got := c.Available(); got != tt.want {
				t.Errorf("Available() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestPaneCommands(t *testing.T) {
	tests := []struct {
		name   string
		window string
		cmds   [][]string
		want   [][]string
	}{
		{
			name:   "no commands",
			window: "w",
			cmds:   nil,
			want:   nil,
		},
		{
			name:   "single command",
			window: "w",
			cmds:   [][]string{{"tsh", "ssh", "host1"}},
			want: [][]string{
				{"new-window", "-n", "w", "tsh", "ssh", "host1"},
				{"select-window", "-t", "w"},
			},
		},
		{
			name:   "multiple commands",
			window: "w",
			cmds:   [][]string{{"tsh", "ssh", "host1"}, {"tsh", "ssh", "host2"}, {"tsh", "ssh", "host3"}},
			want: [][]string{
				{"new-window", "-n", "w", "tsh", "ssh", "host1"},
				{"split-window", "-t", "w", "tsh", "ssh", "host2"},
				{"split-window", "-t", "w", "tsh", "ssh", "host3"},
				{"select-layout", "-t", "w", "tiled"},
				{"set-window-option", "-t", "w", "synchronize-panes", "on"},
				{"select-window", "-t", "w"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := PaneCommands(tt.window, tt.cmds)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("PaneCommands() = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestTmuxClient_OpenSSHPanes_RunsExpectedCommands(t *testing.T) {
	var calls [][]string
	c := &TmuxClient{
		Run: func(path string, args ...string) error {
			calls = append(calls, append([]string{path}, args...))
			return nil
		},
	}

	err := c.OpenSSHPanes("my set", [][]string{{"tsh", "ssh", "h1"}, {"tsh", "ssh", "h2"}})
	if err != nil {
		t.Fatalf("OpenSSHPanes: %v", err)
	}

	want := [][]string{
		{"tmux", "new-window", "-n", "teash-connect", "tsh", "ssh", "h1"},
		{"tmux", "split-window", "-t", "teash-connect", "tsh", "ssh", "h2"},
		{"tmux", "select-layout", "-t", "teash-connect", "tiled"},
		{"tmux", "set-window-option", "-t", "teash-connect", "synchronize-panes", "on"},
		{"tmux", "select-window", "-t", "teash-connect"},
	}
	if !reflect.DeepEqual(calls, want) {
		t.Errorf("commands run = %#v, want %#v", calls, want)
	}
}

func TestTmuxClient_OpenSSHPanes_CapsAtMaxPanes(t *testing.T) {
	var calls int
	c := &TmuxClient{
		Run: func(path string, args ...string) error {
			calls++
			return nil
		},
	}

	cmds := make([][]string, 0, 6)
	for range 6 {
		cmds = append(cmds, []string{"tsh", "ssh", "host"})
	}

	if err := c.OpenSSHPanes("", cmds); err != nil {
		t.Fatalf("OpenSSHPanes: %v", err)
	}

	// multiplexer.MaxPanes hosts => 1 new-window + 3 split-window + 1 select-layout +
	// 1 set-window-option (synchronize-panes) + 1 select-window
	want := multiplexer.MaxPanes + 3
	if calls != want {
		t.Errorf("ran %d tmux commands, want %d", calls, want)
	}
}

func TestTmuxClient_OpenSSHPanes_PropagatesError(t *testing.T) {
	c := &TmuxClient{
		Run: func(path string, args ...string) error {
			return errors.New("boom")
		},
	}

	if err := c.OpenSSHPanes("my set", [][]string{{"tsh", "ssh", "h1"}}); err == nil {
		t.Fatal("expected error")
	}
}
