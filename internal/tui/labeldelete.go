package tui

import (
	"fmt"
	"sort"
	"strings"
)

// labelDeleter drives the 'd' delete-label picker for one server. It only
// lists user-defined labels: teleport's own labels come from tsh and can't be
// removed locally.
type labelDeleter struct {
	hostname string
	labels   map[string]string
	keys     []string // sorted keys of labels still offered for deletion
	cursor   int
}

func newLabelDeleter(hostname string, userLabels map[string]string) labelDeleter {
	keys := make([]string, 0, len(userLabels))
	for k := range userLabels {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return labelDeleter{hostname: hostname, labels: userLabels, keys: keys}
}

// Empty reports whether no labels are left to delete.
func (ld labelDeleter) Empty() bool {
	return len(ld.keys) == 0
}

// HighlightedKey returns the label key under the cursor, or "" if none remain.
func (ld labelDeleter) HighlightedKey() string {
	if ld.cursor < 0 || ld.cursor >= len(ld.keys) {
		return ""
	}
	return ld.keys[ld.cursor]
}

func (ld labelDeleter) moveDown() labelDeleter {
	if ld.cursor < len(ld.keys)-1 {
		ld.cursor++
	}
	return ld
}

func (ld labelDeleter) moveUp() labelDeleter {
	if ld.cursor > 0 {
		ld.cursor--
	}
	return ld
}

// without drops key from the picker, keeping the cursor in range.
func (ld labelDeleter) without(key string) labelDeleter {
	keys := make([]string, 0, len(ld.keys))
	for _, k := range ld.keys {
		if k != key {
			keys = append(keys, k)
		}
	}
	ld.keys = keys
	ld.cursor = min(ld.cursor, max(len(keys)-1, 0))
	return ld
}

func (ld labelDeleter) View() string {
	var sb strings.Builder
	sb.WriteString(stylePurple.Render(fmt.Sprintf("▸ Delete label from %s (enter/x: delete, esc: close):", ld.hostname)) + "\n")
	for i, k := range ld.keys {
		marker := "  "
		keyStr := k
		if i == ld.cursor {
			marker = stylePurple.Render("▸ ")
			keyStr = stylePurple.Render(k)
		}
		fmt.Fprintf(&sb, "%s%s%s\n", marker, keyStr, styleHelp.Render(":"+ld.labels[k]))
	}
	return sb.String()
}
