package sidebar

import (
	"strings"

	"github.com/yorukot/superfile/src/internal/ui"

	"github.com/charmbracelet/x/ansi"

	"github.com/yorukot/superfile/src/internal/common"
)

// Render returns the rendered sidebar string.
func (s *Model) Render(sidebarFocused bool, currentFilePanelLocation string) string {
	if s.Disabled() {
		return ""
	}

	r := ui.SidebarRenderer(s.height, s.width, sidebarFocused)

	// Narrow sidebars have no room for these
	if s.width >= minTitleSidebarWidth {
		r.SetBorderTitle(sidebarTitle)
	}
	if sidebarFocused && s.width >= minReturnHintSidebarWidth {
		hint := sidebarReturnHint
		if s.SelectedDiskLocation() != "" && s.width >= minUnmountHintSidebarWidth {
			hint = sidebarUnmountHint + " | " + hint
		}
		if s.SelectedPinnedLocation() != "" && s.width >= minUnmountHintSidebarWidth {
			hint = renameKey() + " -> rename | " + hint
		}
		if s.SelectedRemoteLocation() != "" && s.width >= minUnmountHintSidebarWidth {
			// Esc is the same everywhere, there is no room for it
			hint = "ctrl+o -> connect | ctrl+d -> duplicate | " + renameKey() + " -> rename"
		}
		r.SetBorderInfoItems(hint)
	}

	if s.NoActualDir() {
		r.AddLines(common.SideBarNoneText)
		return r.Render()
	}
	rows := s.height - common.BorderPadding
	inner := s.width - common.BorderPadding
	leftWidth := (inner - columnGap) / 2 //nolint:mnd // two columns
	rightWidth := inner - columnGap - leftWidth
	left := s.renderColumn(columnLocal, leftWidth, rows, sidebarFocused, currentFilePanelLocation)
	right := s.renderColumn(columnOther, rightWidth, rows, sidebarFocused, currentFilePanelLocation)
	gap := common.SidebarStyle.Render(" ") + common.SidebarDividerStyle.Render("│") + common.SidebarStyle.Render(" ")
	for i := range max(len(left), len(right)) {
		l, rt := padTo("", leftWidth), padTo("", rightWidth)
		if i < len(left) {
			l = left[i]
		}
		if i < len(right) {
			rt = right[i]
		}
		r.AddLines(l + gap + rt)
	}
	return r.Render()
}

// padTo cuts the line to the width, or fills it up with spaces
func padTo(line string, width int) string {
	line = ansi.Truncate(line, width, "")
	return line + common.SidebarStyle.Render(strings.Repeat(" ", max(width-ansi.StringWidth(line), 0)))
}

func dividerText(d directory) string {
	switch d {
	case homeDividerDir:
		return common.SideBarHomeDivider
	case pinnedDividerDir:
		return common.SideBarPinnedDivider
	case remoteDividerDir:
		return common.SideBarRemoteDivider
	case dockerDividerDir:
		return common.SideBarDockerDivider
	}
	return common.SideBarDisksDivider
}

// renderColumn returns the lines of a column, every one of the given width.
// The column is scrolled so that the cursor is visible.
func (s *Model) renderColumn(col, width, rows int, focused bool, curLocation string) []string {
	entries := s.columnEntries(col)
	var lines []string
	for k := s.scrollTo(col, rows); k < len(entries); k++ {
		d := s.directories[entries[k]]
		if len(lines)+entryHeight(d, k == s.scroll[col]) > rows {
			break
		}
		if d.isDivider() {
			if k != s.scroll[col] {
				lines = append(lines, padTo("", width))
			}
			lines = append(lines, padTo(dividerText(d), width))
			continue
		}
		lines = append(lines, s.renderEntry(entries[k], width, focused, curLocation))
	}
	return lines
}

// renderEntry returns the line of a directory
func (s *Model) renderEntry(i, width int, focused bool, curLocation string) string {
	d := s.directories[i]
	if s.renaming && s.cursor == i {
		return padTo(s.renameSel.View(s.rename), width)
	}
	style := common.SidebarStyle
	if d.Location == curLocation {
		style = common.SidebarSelectedStyle
	}
	if s.cursor == i && focused {
		// Like in the file panel, the text stays the same and only the background is emphasized
		if bg := common.SidebarCursorRowBackground(); bg != nil {
			text := ansi.Truncate(shortcutPrefix(d)+d.Icon+" "+d.Name, width, "")
			return style.Background(bg).Width(width).Render(text)
		}
	}
	line := common.FilePanelCursorStyle.Render(shortcutPrefix(d)) + style.Render(d.Icon+" ") + style.Render(d.Name)
	return padTo(line, width)
}

// shortcutPrefix is the two characters before an item. It shows the shortcut of a bookmark.
func shortcutPrefix(d directory) string {
	if d.Shortcut == "" {
		return "  "
	}
	return d.Shortcut + " "
}

// renameKey returns the first key that renames a bookmark
func renameKey() string {
	if keys := common.Hotkeys.FilePanelItemRename; len(keys) > 0 && keys[0] != "" {
		return keys[0]
	}
	return "rename"
}
