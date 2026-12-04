// Package rex provides a thin, testable wrapper around the rex CLI for
// opening multiple SSH sessions as panes in a single rex window.
package rex

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/willgorman/teash/internal/multiplexer"
)

// maxWindowLabelLen is the longest window (tab) label rex accepts.
const maxWindowLabelLen = 128

// terminalFlavor is the rex block creator for a terminal running a command.
const terminalFlavor = "com.superlogical.terminal.shell"

// maxLabelLen is the longest block label rex accepts.
const maxLabelLen = 128

// failureHoldMs is how long a pane's program must run before rex will close
// the pane when it exits non-zero. A `tsh ssh` that fails (bad profile,
// unreachable proxy, ...) usually does so within a few seconds, and without
// this rex would close the pane before the error could be read.
const failureHoldMs = 15000

// inheritedEnvPrefixes selects the variables from teash's own environment
// that are copied into each pane. Rex starts panes from the rex server's
// environment, not from the caller's, so settings exported in the user's
// shell (e.g. TELEPORT_* in ~/.zshrc) would otherwise be missing and
// `tsh ssh` would behave differently than it does for a single-host
// connect. Panes start their command directly (no login shell) so startup
// files can't rewrite these either. Kept narrow because rex saves pane env.
var inheritedEnvPrefixes = []string{"PATH=", "SSH_AUTH_SOCK=", "TELEPORT_", "TSH_"}

var _ multiplexer.Client = (*RexClient)(nil)

// RexClient implements multiplexer.Client by shelling out to the rex binary.
type RexClient struct {
	// RexPath is the path to the rex binary. Defaults to "rex".
	RexPath string

	// Getenv and LookPath are overridable for testing; they default to
	// os.Getenv and exec.LookPath respectively.
	Getenv   func(key string) string
	LookPath func(file string) (string, error)

	// Environ returns teash's environment; overridable for testing.
	// Defaults to os.Environ.
	Environ func() []string

	// Run executes a rex invocation and returns its stdout; overridable for
	// testing. Defaults to running exec.Command(path, args...).
	Run func(path string, args ...string) ([]byte, error)
}

// NewClient creates a RexClient using the default rex binary.
func NewClient() *RexClient {
	return &RexClient{}
}

func (c *RexClient) path() string {
	if c.RexPath != "" {
		return c.RexPath
	}
	return "rex"
}

func (c *RexClient) getenv(key string) string {
	if c.Getenv != nil {
		return c.Getenv(key)
	}
	return os.Getenv(key)
}

func (c *RexClient) environ() []string {
	if c.Environ != nil {
		return c.Environ()
	}
	return os.Environ()
}

func (c *RexClient) lookPath(file string) (string, error) {
	if c.LookPath != nil {
		return c.LookPath(file)
	}
	return exec.LookPath(file)
}

func (c *RexClient) run(args ...string) ([]byte, error) {
	if c.Run != nil {
		return c.Run(c.path(), args...)
	}
	var stderr bytes.Buffer
	cmd := exec.Command(c.path(), args...) //nolint:gosec // args are fixed rex subcommands plus IDs and a JSON payload, not shell-interpreted
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if msg := strings.TrimPrefix(strings.TrimSpace(stderr.String()), "Error: "); msg != "" {
			return out, fmt.Errorf("%s", msg)
		}
	}
	return out, err
}

// Name returns "rex".
func (c *RexClient) Name() string { return "rex" }

// Available reports whether rex is installed and teash is running inside a
// rex terminal pane (i.e. the REX_BLOCK environment variable is set).
func (c *RexClient) Available() bool {
	if c.getenv("REX_BLOCK") == "" {
		return false
	}
	_, err := c.lookPath(c.path())
	return err == nil
}

// OpenSSHPanes opens a rex window in the session containing teash's own
// pane, with one tiled pane per entry in cmds (each a full argv, e.g.
// []string{"/usr/bin/tsh", "ssh", "host"}), and switches the Rex app to it.
// The whole layout is created in a single API call, so either every pane
// opens or none do. The tab is labelled title (truncated to rex's limit), or
// after its hosts (see WindowLabel) when title is empty. If the panes open
// but the app can't be switched, a *multiplexer.SwitchError is returned.
// cmds beyond multiplexer.MaxPanes are ignored.
func (c *RexClient) OpenSSHPanes(title string, cmds [][]string) error {
	if len(cmds) > multiplexer.MaxPanes {
		cmds = cmds[:multiplexer.MaxPanes]
	}
	block := c.getenv("REX_BLOCK")
	label := WindowLabel(cmds)
	if title != "" {
		label = truncateLabel(title, maxWindowLabelLen)
	}
	args, err := NewWindowArgs(block, label, cmds, InheritedEnv(c.environ()))
	if err != nil || args == nil {
		return err
	}
	out, err := c.run(args...)
	if err != nil {
		return fmt.Errorf("rex session.new_window: %w", err)
	}
	var created struct {
		WindowID string `json:"window_id"`
	}
	if err := json.Unmarshal(out, &created); err != nil || created.WindowID == "" {
		return &multiplexer.SwitchError{Reason: "couldn't read the new rex tab's ID"}
	}
	return c.showWindow(block, created.WindowID)
}

// showWindow asks every Rex app attached to block's session to display
// windowID. Making the window the session's active one isn't enough: each
// app keeps its own tab selection, which only a client action can change,
// and apps refuse client actions unless Remote Control is turned on. If no
// app could be switched, it returns a *multiplexer.SwitchError.
func (c *RexClient) showWindow(block, windowID string) error {
	out, err := c.run("session", "inspect", block, "--json")
	if err != nil {
		return &multiplexer.SwitchError{Reason: err.Error()}
	}
	var session struct {
		SessionID string `json:"session_id"`
	}
	if err := json.Unmarshal(out, &session); err != nil || session.SessionID == "" {
		return &multiplexer.SwitchError{Reason: "couldn't read the rex session ID"}
	}

	out, err = c.run("client", "ls", "-s", block, "--json")
	if err != nil {
		return &multiplexer.SwitchError{Reason: err.Error()}
	}
	var clients struct {
		Clients []struct {
			ClientID string `json:"client_id"`
			Info     struct {
				Kind string `json:"kind"`
			} `json:"info"`
		} `json:"clients"`
	}
	if err := json.Unmarshal(out, &clients); err != nil {
		return &multiplexer.SwitchError{Reason: "couldn't read the rex client list"}
	}

	var firstErr error
	for _, cl := range clients.Clients {
		if cl.Info.Kind != "app" {
			continue
		}
		_, err := c.run(SelectWindowArgs(cl.ClientID, session.SessionID, windowID)...)
		if err == nil {
			return nil
		}
		if firstErr == nil {
			firstErr = err
		}
	}
	if firstErr != nil {
		return &multiplexer.SwitchError{Reason: firstErr.Error()}
	}
	return nil // no app is showing this session; nothing to switch
}

// WindowLabel names the multi-connect tab after the hosts in it, e.g.
// "web1, web2, db1". Each host is taken from the last argument of its
// command (dropping any "login@" prefix) and shortened to its first DNS
// label, unless that would make two hosts look the same. If the label
// would exceed rex's limit, the hosts that don't fit are summarized as
// "+N".
func WindowLabel(cmds [][]string) string {
	full := make([]string, 0, len(cmds))
	for _, cmd := range cmds {
		if len(cmd) == 0 {
			continue
		}
		host := cmd[len(cmd)-1]
		if i := strings.LastIndex(host, "@"); i >= 0 {
			host = host[i+1:]
		}
		full = append(full, host)
	}

	names := make([]string, len(full))
	seen := map[string]bool{}
	for i, h := range full {
		short, _, _ := strings.Cut(h, ".")
		if seen[short] {
			names = full
			break
		}
		seen[short] = true
		names[i] = short
	}

	label := ""
	for i, n := range names {
		suffix := ""
		if rest := len(names) - i - 1; rest > 0 {
			suffix = fmt.Sprintf(", +%d", rest)
		}
		next := n
		if label != "" {
			next = label + ", " + n
		}
		if len([]rune(next+suffix)) <= maxWindowLabelLen {
			label = next
			continue
		}
		if label == "" {
			// Even the first host alone doesn't fit: truncate it.
			keep := maxWindowLabelLen - len([]rune(suffix)) - 1
			return string([]rune(n)[:keep]) + "…" + suffix
		}
		// label fit alongside this same "+N" summary on the previous step.
		return label + fmt.Sprintf(", +%d", len(names)-i)
	}
	return label
}

// truncateLabel shortens s to at most limit characters, marking the cut
// with "…".
func truncateLabel(s string, limit int) string {
	r := []rune(s)
	if len(r) <= limit {
		return s
	}
	return string(r[:limit-1]) + "…"
}

// SelectWindowArgs returns the rex argv that asks the app client to display
// windowID in sessionID.
func SelectWindowArgs(clientID, sessionID, windowID string) []string {
	return []string{"-C", clientID, "do", "session.select", "session_id=" + sessionID, "window_id=" + windowID}
}

// InheritedEnv picks the entries of environ (KEY=VALUE form) that should be
// carried into each pane; see inheritedEnvPrefixes.
func InheritedEnv(environ []string) map[string]string {
	env := map[string]string{}
	for _, kv := range environ {
		for _, p := range inheritedEnvPrefixes {
			if strings.HasPrefix(kv, p) {
				k, v, _ := strings.Cut(kv, "=")
				env[k] = v
				break
			}
		}
	}
	return env
}

// NewWindowArgs returns the rex argv that creates a window labelled windowName
// in the session holding block, laid out as a grid with one terminal per
// entry in cmds, each started with env set. Passing a block ID as the
// session makes rex use the session that contains it. Returns nil if cmds
// is empty.
func NewWindowArgs(block, windowName string, cmds [][]string, env map[string]string) ([]string, error) {
	if len(cmds) == 0 {
		return nil, nil
	}
	payload, err := json.Marshal(map[string]any{
		// Switch to the new tab; rex focuses its first pane.
		"focus":        true,
		"window_label": windowName,
		"layout":       layout(cmds, env),
	})
	if err != nil {
		return nil, fmt.Errorf("encoding rex layout: %w", err)
	}
	return []string{"api", "call", "-s", block, "session.new_window", string(payload)}, nil
}

// node is a rex layout node: either a block or a split of two nodes.
type node struct {
	Block *block `json:"block,omitempty"`
	Split *split `json:"split,omitempty"`
}

type block struct {
	Flavor  string       `json:"flavor"`
	Label   string       `json:"label,omitempty"`
	Options blockOptions `json:"options"`
}

type blockOptions struct {
	Shell   string            `json:"shell"`
	Command []string          `json:"command"`
	Env     map[string]string `json:"env,omitempty"`
	Exit    exitOptions       `json:"exit"`
}

type exitOptions struct {
	QuickExitThresholdMs int `json:"quick_exit_threshold_ms"`
}

type split struct {
	Direction string `json:"direction"` // "horizontal" (side by side) or "vertical" (stacked)
	Before    node   `json:"before"`
	After     node   `json:"after"`
}

// layout tiles cmds as a grid, approximating tmux's "tiled" layout:
// one pane fills the window, two sit side by side, three put two on top
// and one full-width below, and four form a 2x2 grid. Panes are created in
// cmds order (left-to-right, top-to-bottom) and the first gets focus.
func layout(cmds [][]string, env map[string]string) node {
	leaf := func(cmd []string) node {
		label := ""
		if len(cmd) > 0 {
			label = cmd[len(cmd)-1]
		}
		if r := []rune(label); len(r) > maxLabelLen {
			label = string(r[:maxLabelLen])
		}
		return node{Block: &block{Flavor: terminalFlavor, Label: label, Options: blockOptions{
			Shell:   "none", // start cmd directly; a login shell's startup files could change PATH/env
			Command: cmd,
			Env:     env,
			Exit:    exitOptions{QuickExitThresholdMs: failureHoldMs},
		}}}
	}
	row := func(cmds [][]string) node {
		if len(cmds) == 1 {
			return leaf(cmds[0])
		}
		return node{Split: &split{Direction: "horizontal", Before: leaf(cmds[0]), After: leaf(cmds[1])}}
	}

	if len(cmds) <= 2 {
		return row(cmds)
	}
	return node{Split: &split{Direction: "vertical", Before: row(cmds[:2]), After: row(cmds[2:])}}
}
