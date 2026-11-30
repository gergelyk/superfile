package sidebar

import (
	"log/slog"

	"github.com/yorukot/superfile/src/internal/common"
	"github.com/yorukot/superfile/src/pkg/utils"
)

// isDivider returns true if the directory is one of the section dividers.
func (d directory) isDivider() bool {
	return d == homeDividerDir || d == pinnedDividerDir || d == remoteDividerDir || d == dockerDividerDir ||
		d == diskDividerDir
}

// requiredHeight returns the number of terminal lines required to render this item.
func (d directory) requiredHeight() int {
	if d.isDivider() {
		return dividerDirHeight
	}
	return 1
}

// NoActualDir returns true if the sidebar contains only dividers and no actual directories.
func (s *Model) NoActualDir() bool {
	for _, d := range s.directories {
		if !d.isDivider() {
			return false
		}
	}
	return true
}

// isCursorInvalid returns true if the current cursor position is out of bounds or points to a divider.
func (s *Model) isCursorInvalid() bool {
	return s.cursor < 0 || s.cursor >= len(s.directories) || s.directories[s.cursor].isDivider()
}

// resetCursor moves the cursor to the first selectable directory in the sidebar.
func (s *Model) resetCursor() {
	s.cursor = 0
	// Move to first non Divider dir
	for i, d := range s.directories {
		if !d.isDivider() {
			s.cursor = i
			return
		}
	}
	// If all directories are divider, code will reach here. and s.cursor will stay 0
	// Or s.directories is empty
}

// SearchBarFocused returns whether the search bar is focused
func (s *Model) SearchBarFocused() bool {
	return s.searchBar.Focused()
}

// SearchBarBlur removes focus from the search bar
func (s *Model) SearchBarBlur() {
	s.searchBar.Blur()
}

// SearchBarFocus sets focus on the search bar
func (s *Model) SearchBarFocus() {
	s.searchBar.Focus()
	s.searchSel.SelectAll(&s.searchBar)
}

// IsRenaming returns whether the sidebar is currently in renaming mode
func (s *Model) IsRenaming() bool {
	return s.renaming
}

// GetCurrentDirectoryLocation returns the location of the currently selected directory
func (s *Model) GetCurrentDirectoryLocation() string {
	if s.isCursorInvalid() || s.NoActualDir() {
		return ""
	}
	return s.directories[s.cursor].Location
}

// GetCurrentDirectory returns the name and the location of the currently selected directory
func (s *Model) GetCurrentDirectory() (string, string) {
	if s.isCursorInvalid() || s.NoActualDir() {
		return "", ""
	}
	return s.directories[s.cursor].Name, s.directories[s.cursor].Location
}

// isPinnedSection tells if the directories of the section are user's pins, which can be renamed and unpinned
func isPinnedSection(section string) bool {
	return section == utils.SidebarSectionPinned || section == utils.SidebarSectionRemote ||
		section == utils.SidebarSectionDocker
}

// GetWidth returns the current width of the sidebar.
func (m *Model) GetWidth() int {
	return m.width
}

// GetHeight returns the current height of the sidebar.
func (m *Model) GetHeight() int {
	return m.height
}

// SetHeight updates the height of the sidebar, ensuring it meets the minimum requirement.
func (m *Model) SetHeight(height int) {
	if height < minHeight {
		slog.Error("Attempted to set too low height to sidebar", "height", height)
		return
	}
	m.height = height
}

// SetMaxHeight makes the sidebar only as high as its content, but not higher than maxHeight.
func (m *Model) SetMaxHeight(maxHeight int) {
	m.maxHeight = maxHeight
	m.fitHeight()
}

func (m *Model) fitHeight() {
	if m.maxHeight <= 0 {
		return
	}
	content := sideBarInitialHeight + common.BorderPadding
	for _, d := range m.directories {
		content += d.requiredHeight()
	}
	m.height = max(min(content, m.maxHeight), minHeight)
}

// SetWidth updates the total width of the sidebar, with borders
func (m *Model) SetWidth(width int) {
	if m.disabled || width == m.width {
		return
	}
	m.width = width
	m.searchBar.SetWidth(max(width-common.BorderPadding-searchBarPadding, 1))
}

// Disabled returns true if the sidebar is currently disabled.
func (m *Model) Disabled() bool {
	return m.disabled
}
