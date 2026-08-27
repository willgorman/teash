// Package tmux provides a thin, testable wrapper around the tmux CLI for
// opening multiple SSH sessions as panes in a single tmux window.
package tmux

import (
	"fmt"
	"os"
	"os/exec"
)

// MaxPanes is the maximum number of hosts that can be opened as tmux panes
// in a single multi-connect action.
const MaxPanes = 4

// windowName is the tmux window that multi-connect sessions are opened in.
const windowName = "teash-connect"

// Client defines tmux operations needed to support multi-host connect.
type Client interface {
	// Available reports whether tmux is installed and teash is currently
	// running inside an active tmux session.
	Available() bool

	// OpenSSHPanes opens a new tmux window with one pane per command,
	// tiled, and switches the client to it.
	OpenSSHPanes(cmds [][]string) error
}

// TmuxClient implements Client by shelling out to the tmux binary.
type TmuxClient struct {
	// TmuxPath is the path to the tmux binary. Defaults to "tmux".
	TmuxPath string

	// Getenv and LookPath are overridable for testing; they default to
	// os.Getenv and exec.LookPath respectively.
	Getenv   func(key string) string
	LookPath func(file string) (string, error)

	// Run executes a tmux invocation; overridable for testing. Defaults to
	// running exec.Command(path, args...).
	Run func(path string, args ...string) error
}

// NewClient creates a TmuxClient using the default tmux binary.
func NewClient() *TmuxClient {
	return &TmuxClient{}
}

func (c *TmuxClient) path() string {
	if c.TmuxPath != "" {
		return c.TmuxPath
	}
	return "tmux"
}

func (c *TmuxClient) getenv(key string) string {
	if c.Getenv != nil {
		return c.Getenv(key)
	}
	return os.Getenv(key)
}

func (c *TmuxClient) lookPath(file string) (string, error) {
	if c.LookPath != nil {
		return c.LookPath(file)
	}
	return exec.LookPath(file)
}

func (c *TmuxClient) run(args ...string) error {
	if c.Run != nil {
		return c.Run(c.path(), args...)
	}
	return exec.Command(c.path(), args...).Run() //nolint:gosec // args are fixed tmux subcommands plus caller-controlled argv, not shell-interpreted
}

// Available reports whether tmux is installed and teash is running inside
// an active tmux session (i.e. the TMUX environment variable is set).
func (c *TmuxClient) Available() bool {
	if c.getenv("TMUX") == "" {
		return false
	}
	_, err := c.lookPath(c.path())
	return err == nil
}

// OpenSSHPanes opens a tmux window with one pane per entry in cmds (each a
// full argv, e.g. []string{"tsh", "ssh", "host"}), tiled, and switches to
// it. cmds beyond MaxPanes are ignored.
func (c *TmuxClient) OpenSSHPanes(cmds [][]string) error {
	if len(cmds) > MaxPanes {
		cmds = cmds[:MaxPanes]
	}
	for _, args := range PaneCommands(windowName, cmds) {
		if err := c.run(args...); err != nil {
			return fmt.Errorf("tmux %s: %w", args[0], err)
		}
	}
	return nil
}

// PaneCommands returns the sequence of tmux argv invocations needed to open
// a window named windowName with one pane per entry in cmds, tiled and
// focused. When there's more than one pane, input is broadcast to every
// pane in the window (synchronize-panes) so a command typed once runs on
// every host at once. Returns nil if cmds is empty.
func PaneCommands(windowName string, cmds [][]string) [][]string {
	if len(cmds) == 0 {
		return nil
	}

	result := [][]string{
		append([]string{"new-window", "-n", windowName}, cmds[0]...),
	}
	for _, c := range cmds[1:] {
		result = append(result, append([]string{"split-window", "-t", windowName}, c...))
	}
	if len(cmds) > 1 {
		result = append(result, []string{"select-layout", "-t", windowName, "tiled"})
		result = append(result, []string{"set-window-option", "-t", windowName, "synchronize-panes", "on"})
	}
	result = append(result, []string{"select-window", "-t", windowName})

	return result
}
