package tui

import "github.com/charmbracelet/bubbletea"

// Key constants for the TUI.
const (
	KeyQuit          = "q"
	KeyUp            = "k"
	KeyDown          = "j"
	KeyUpArrow       = "up"
	KeyDownArrow     = "down"
	KeyCtrlPrev      = "ctrl+p"
	KeyCtrlNext      = "ctrl+n"
	KeyEnter         = "enter"
	KeyRefresh       = "r"
	KeyAddLabel      = "a"
	KeyDeleteLabel   = "d"
	KeyImport        = "i"
	KeyImportAnsible = "I"
	KeyExport        = "e"
	KeySelect        = " "
	KeySearch        = "/"
	KeyColFilter     = "c"
	KeyEscape        = "esc"
	KeyToggle        = " "
	KeyClearFilter   = "x"
	KeySaveFilter    = "s"
	KeyFilterSets    = "f"
	KeyToggleScope   = "tab"
)

func isKey(msg tea.KeyMsg, keys ...string) bool {
	for _, k := range keys {
		if msg.String() == k {
			return true
		}
	}
	return false
}
