package internal

import (
	"log/slog"
	"os"
	"path/filepath"

	tea "charm.land/bubbletea/v2"

	"github.com/yorukot/superfile/src/pkg/utils"

	variable "github.com/yorukot/superfile/src/config"
	"github.com/yorukot/superfile/src/internal/archive"
	"github.com/yorukot/superfile/src/internal/common"
	"github.com/yorukot/superfile/src/internal/remote"
)

// Back to parent directory
func (m *model) parentDirectory() {
	err := m.getFocusedFilePanel().ParentDirectory()
	if err != nil {
		slog.Error("Error while changing to parent directory", "error", err)
	}
}

// Go to the home directory. On a remote location it is the home directory of the account on the
// server, or the root of a WebDAV server or a container.
func (m *model) homeDirectory() {
	home := variable.HomeDir
	if host, _, ok := remote.Split(m.getFocusedFilePanel().Location); ok {
		remoteHome, err := remote.Home(host)
		if err != nil {
			slog.Error("Error while getting the remote home directory", "error", err)
			return
		}
		home = remoteHome
	}
	if err := m.updateCurrentFilePanelDir(home); err != nil {
		slog.Error("Error while changing to home directory", "error", err)
	}
}

// enterPanel enters a directory, opens a file with default application, or writes
// selected/focused paths to the chooser file and exits if --chooser-file mode is enabled.
func (m *model) enterPanel() tea.Cmd {
	panel := m.getFocusedFilePanel()

	if panel.Empty() {
		return nil
	}
	selectedItem := panel.GetFocusedItem()
	if selectedItem.Directory {
		targetPath := selectedItem.Location

		if selectedItem.Info.Mode()&os.ModeSymlink != 0 && !remote.IsPath(targetPath) {
			var symlinkErr error
			targetPath, symlinkErr = filepath.EvalSymlinks(targetPath)
			if symlinkErr != nil {
				return nil
			}

			// targetPath shouldn't be a link now, so Stat and Lstat should be same
			if targetInfo, lstatErr := os.Lstat(targetPath); lstatErr != nil || !targetInfo.IsDir() {
				return nil
			}
		}
		// TODO : Propagate error out from this this function. Return here, instead of logging
		err := m.updateCurrentFilePanelDir(targetPath)
		if err != nil {
			slog.Error("Error while changing to directory", "error", err, "target", targetPath)
		}
		return nil
	}

	if archive.IsArchiveName(selectedItem.Name) {
		err := m.updateCurrentFilePanelDir(selectedItem.Location)
		if err == nil {
			return nil
		}
		slog.Error("Cannot browse archive, opening it instead", "error", err)
	}

	if variable.ChooserFile != "" {
		chooserErr := m.chooserFileWriteAndQuit(m.getSelectedOrFocusedPaths(panel))
		if chooserErr == nil {
			return nil
		}
		// Continue with preview if file is not writable
		slog.Error("Error while writing to chooser file, continuing with file open", "error", chooserErr)
	}
	// Other files are not opened with Enter
	return nil
}

// Switch to the directory where the sidebar cursor is located
func (m *model) sidebarSelectDirectory() tea.Cmd {
	// We can't do this when we have only divider directories
	// m.sidebarModel.directories[m.sidebarModel.cursor].location would point to a divider dir.
	if m.sidebarModel.NoActualDir() {
		return nil
	}
	// TODO(Refactor): Move this to a function m.ResetFocus()
	location := m.sidebarModel.GetCurrentDirectoryLocation()
	bookmarkName, _ := m.sidebarModel.GetCurrentDirectory()
	if host, _, ok := remote.Split(location); ok && !remote.Connected(host) && !host.IsDocker() {
		// Passwords are never saved, so the connection has to be made again
		m.focusPanel = nonePanelFocus
		m.getFocusedFilePanel().IsFocused = true
		return m.openRemoteModal(host, location, bookmarkName)
	}
	if host, _, ok := remote.Split(location); ok {
		return m.openRemoteBookmark(host, bookmarkName, location)
	}
	m.focusPanel = nonePanelFocus
	panel := m.getFocusedFilePanel()

	err := m.updateCurrentFilePanelDir(location)
	if err != nil {
		slog.Error("Error switching to sidebar directory", "error", err)
	} else {
		panel.BookmarkName, panel.BookmarkLocation = bookmarkName, location
	}
	panel.IsFocused = true
	return nil
}

// sidebarConnectKey opens the connection dialog of the remote bookmark under the cursor
const sidebarConnectKey = "ctrl+o"

// sidebarConnectDialog shows the connection dialog of the remote bookmark under the cursor, also if
// the server is connected already. Containers have nothing to configure.
func (m *model) sidebarConnectDialog() tea.Cmd {
	if m.sidebarModel.NoActualDir() {
		return nil
	}
	location := m.sidebarModel.GetCurrentDirectoryLocation()
	host, _, ok := remote.Split(location)
	if !ok || host.IsDocker() {
		return nil
	}
	bookmarkName, _ := m.sidebarModel.GetCurrentDirectory()
	m.focusPanel = nonePanelFocus
	m.getFocusedFilePanel().IsFocused = true
	return m.openRemoteModal(host, location, bookmarkName)
}

// Toggle dotfile display or not
func (m *model) toggleDotFileController() {
	m.fileModel.ToggleDotFile()
	err := utils.WriteBoolFile(variable.ToggleDotFile, m.fileModel.DisplayDotFiles)
	if err != nil {
		slog.Error("Error while updating toggleDotFile data", "error", err)
	}
}

// Toggle dotfile display or not
func (m *model) toggleFooterController() tea.Cmd {
	m.footerPeek = false
	m.toggleFooter = !m.toggleFooter
	err := utils.WriteBoolFile(variable.ToggleFooter, m.toggleFooter)
	if err != nil {
		slog.Error("Error while updating toggleFooter data", "error", err)
	}
	m.setHeightValues()
	return m.updateComponentDimensions()
}

// Focus on search bar
func (m *model) searchBarFocus() {
	panel := m.getFocusedFilePanel()
	if panel.SearchBar.Focused() {
		panel.SearchBar.Blur()
	} else {
		panel.SearchBar.Focus()
		panel.SearchSel.SelectAll(&panel.SearchBar)
		m.firstTextInput = true
	}

	// config search bar width
	panel.SearchBar.SetWidth(m.fileModel.SinglePanelWidth - common.InnerPadding - 1)
}

func (m *model) sidebarSearchBarFocus() {
	if m.sidebarModel.SearchBarFocused() {
		// Ideally Code should never reach here. Once sidebar is focused, we should
		// not cause sidebarSearchBarFocus() event by pressing search key
		slog.Error("sidebarSearchBarFocus() called on Focused sidebar")
		m.sidebarModel.SearchBarBlur()
		return
	}
	m.sidebarModel.SearchBarFocus()
	m.firstTextInput = true
}
