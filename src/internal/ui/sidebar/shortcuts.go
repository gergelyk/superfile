package sidebar

import (
	"slices"
	"strings"
	"unicode"

	"github.com/yorukot/superfile/src/internal/common"
	"github.com/yorukot/superfile/src/pkg/utils"
)

const fallbackShortcutKeys = "123456789abcdefghijklmnopqrstuvwxyz"

// SidebarKeys returns the keys that do something in the focused sidebar. Shortcuts never use them.
func SidebarKeys() []string {
	h := common.Hotkeys
	var keys []string
	for _, list := range [][]string{
		h.ListUp, h.ListDown, h.PageUp, h.PageDown, h.ListJumpUp, h.ListJumpDown,
		h.NextFilePanel, h.Confirm, h.FilePanelItemRename, h.DeleteItems, h.SearchBar,
	} {
		keys = append(keys, list...)
	}
	return keys
}

func isBookmark(d directory) bool {
	return d.Section == utils.SidebarSectionPinned || d.Section == utils.SidebarSectionRemote
}

// assignShortcuts gives every bookmark a key: the first letter (or digit) of its name that is still
// free, otherwise the first free key of 1-9, a-z. Without a free key, the bookmark has no shortcut.
func assignShortcuts(dirs []directory) {
	taken := map[string]bool{"j": true, "k": true}
	for _, k := range SidebarKeys() {
		taken[k] = true
	}
	for i := range dirs {
		dirs[i].Shortcut = ""
		if !isBookmark(dirs[i]) {
			continue
		}
		if key := pickShortcut(dirs[i].Name, taken); key != "" {
			taken[key] = true
			dirs[i].Shortcut = key
		}
	}
}

func pickShortcut(name string, taken map[string]bool) string {
	for _, r := range strings.ToLower(name) {
		key := string(r)
		if r < unicode.MaxASCII && strings.ContainsRune(fallbackShortcutKeys, r) && !taken[key] {
			return key
		}
	}
	for _, r := range fallbackShortcutKeys {
		if key := string(r); !taken[key] {
			return key
		}
	}
	return ""
}

// SelectShortcut moves the cursor to the bookmark with the shortcut. It returns false if there is none.
func (s *Model) SelectShortcut(key string) bool {
	if key == "" || key == "j" || key == "k" || slices.Contains(SidebarKeys(), key) {
		return false
	}
	for i, d := range s.directories {
		if d.Shortcut == key {
			s.cursor = i
			s.updateRenderIndex()
			return true
		}
	}
	return false
}
