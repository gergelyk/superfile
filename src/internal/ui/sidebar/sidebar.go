package sidebar

import (
	"log/slog"
	"slices"

	tea "charm.land/bubbletea/v2"

	variable "github.com/yorukot/superfile/src/config"
	"github.com/yorukot/superfile/src/internal/common"
	"github.com/yorukot/superfile/src/internal/remote"
	"github.com/yorukot/superfile/src/pkg/utils"
)

// PinnedItemRename initiates the rename process for the currently selected pinned directory.
func (s *Model) PinnedItemRename() {
	// We have not selected a pinned directory, rename is not allowed
	if s.SelectedPinnedLocation() == "" {
		return
	}

	nameLen := len(s.directories[s.cursor].Name)
	cursorPos := nameLen

	s.renaming = true
	s.rename = common.GeneratePinnedRenameTextInput(cursorPos, s.directories[s.cursor].Name)
	s.renameSel.SelectAll(&s.rename)
}

// CancelSidebarRename aborts the rename process for a pinned directory.
func (s *Model) CancelSidebarRename() {
	s.rename.Blur()
	s.renaming = false
}

// ConfirmSidebarRename finalizes the rename process and saves changes to the pinned directories file.
func (s *Model) ConfirmSidebarRename() {
	itemLocation := s.directories[s.cursor].Location
	newItemName := s.rename.Value()
	// This is needed to update the current pinned directory data loaded into memory
	s.directories[s.cursor].Name = newItemName

	// recover the state of rename
	s.CancelSidebarRename()

	pinnedDirs := s.pinnedMgr.Load()
	// Call getPinnedDirectories, instead of using what is stored in sidebar.directories
	// sidebar.directories could have less directories in case a search filter is used
	for i := range pinnedDirs {
		// Considering the situation when many
		if pinnedDirs[i].Location == itemLocation {
			pinnedDirs[i].Name = newItemName
		}
	}

	if err := s.pinnedMgr.Save(pinnedDirs); err != nil {
		slog.Error("error saving pinned directories", "error", err)
	}
}

// UpdateState handles the sidebar's state updates in response to Bubble Tea messages.
func (s *Model) UpdateState(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	if s.renaming {
		if !s.renameSel.HandleKey(&s.rename, msg) {
			s.rename, cmd = common.UpdateTextInput(s.rename, msg)
		}
	} else if s.searchBar.Focused() {
		if !s.searchSel.HandleKey(&s.searchBar, msg) {
			s.searchBar, cmd = common.UpdateTextInput(s.searchBar, msg)
		}
	}

	if s.cursor < 0 {
		s.cursor = 0
	}
	return cmd
}

// HandleSearchBarKey processes key events specifically for the sidebar's search bar.
func (s *Model) HandleSearchBarKey(msg string) {
	switch {
	case slices.Contains(common.Hotkeys.CancelTyping, msg):
		s.SearchBarBlur()
		s.searchBar.SetValue("")
	case slices.Contains(common.Hotkeys.ConfirmTyping, msg):
		s.SearchBarBlur()
		s.resetCursor()
	}
	s.fitHeight()
}

// UpdateDirectories refreshes the list of directories based on the search query or section configuration.
func (s *Model) UpdateDirectories() {
	if s.Disabled() {
		return
	}
	if s.searchBar.Value() != "" {
		s.directories = getFilteredDirectories(s.searchBar.Value(), s.pinnedMgr, s.sections)
	} else {
		s.directories = getDirectories(s.pinnedMgr, s.sections)
	}
	// This is needed, as due to filtering, the cursor might be invalid
	if s.isCursorInvalid() {
		s.resetCursor()
	}
}

// PinDirectory adds a directory to the pinned list.
func (s *Model) PinDirectory(dir string, name string) error {
	return s.pinnedMgr.Add(dir, name)
}

// UnpinDirectory removes a directory from the pinned list.
func (s *Model) UnpinDirectory(dir string) error {
	return s.pinnedMgr.Remove(dir)
}

// SelectedPinnedLocation returns the location of the pinned directory under the cursor,
// or "" if the cursor is not on a pinned directory.
func (s *Model) SelectedPinnedLocation() string {
	if s.isCursorInvalid() || !isPinnedSection(s.directories[s.cursor].Section) {
		return ""
	}
	return s.directories[s.cursor].Location
}

// SelectedRemoteLocation returns the location of the SSH or WebDAV bookmark under the cursor,
// or "" if the cursor is on something else.
func (s *Model) SelectedRemoteLocation() string {
	if s.isCursorInvalid() {
		return ""
	}
	loc := s.directories[s.cursor].Location
	if host, _, ok := remote.Split(loc); ok && !host.IsDocker() {
		return loc
	}
	return ""
}

// SelectedDiskLocation returns the mount point of the disk under the cursor that can be unmounted,
// or "" if the cursor is on something else, or on the root disk.
func (s *Model) SelectedDiskLocation() string {
	if s.isCursorInvalid() || s.directories[s.cursor].Section != utils.SidebarSectionDisks {
		return ""
	}
	loc := s.directories[s.cursor].Location
	if loc == "/" {
		return ""
	}
	return loc
}

// New initializes and returns a new Model for the sidebar correctly set up with configuration.
func New() Model {
	if common.Config.SidebarWidth == 0 {
		return Model{
			disabled: true,
		}
	}
	// pinnedMgr is created here, can be done higher up in the call chain
	pinnedMgr := NewPinnedFileManager(variable.PinnedFile)
	s := Model{
		renderIndex: 0,
		searchBar:   common.GenerateSearchBar(),
		pinnedMgr:   &pinnedMgr,
		width:       common.Config.SidebarWidth + common.BorderPadding,
		height:      minHeight,
		disabled:    false,
		sections:    common.Config.SidebarSections,
	}

	s.directories = getDirectories(&pinnedMgr, s.sections)
	s.searchBar.SetWidth(max(s.width-common.BorderPadding-searchBarPadding, 1))
	s.searchBar.Placeholder = "Search (" + common.Hotkeys.SearchBar[0] + ")"
	return s
}
