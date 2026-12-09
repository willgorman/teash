// Package multiplexer defines the interface teash uses to open multiple SSH
// sessions side by side in a terminal multiplexer (tmux, rex, ...).
package multiplexer

// MaxPanes is the maximum number of hosts that can be opened as panes in a
// single multi-connect action.
const MaxPanes = 4

// Client defines the multiplexer operations needed to support multi-host
// connect.
type Client interface {
	// Name is the multiplexer's short display name, e.g. "tmux".
	Name() string

	// Available reports whether the multiplexer is installed and teash is
	// currently running inside one of its sessions.
	Available() bool

	// OpenSSHPanes opens a new window with one pane per command (each a
	// full argv, e.g. []string{"tsh", "ssh", "host"}), tiled, and switches
	// to it. title, if non-empty, is a preferred name for the window; a
	// multiplexer may ignore it or pick its own name when it's empty.
	OpenSSHPanes(title string, cmds [][]string) error
}

// Detect returns the first available client, or nil if none are. Order
// matters: pass the innermost-likely multiplexer first (e.g. tmux running
// inside a rex pane should win over rex).
func Detect(clients ...Client) Client {
	for _, c := range clients {
		if c != nil && c.Available() {
			return c
		}
	}
	return nil
}

// SwitchError reports that OpenSSHPanes opened the panes but couldn't switch
// the user's view to them. Callers should treat it as a notice, not a
// failure.
type SwitchError struct {
	Reason string
}

func (e *SwitchError) Error() string {
	return "opened panes but couldn't switch to them: " + e.Reason
}
