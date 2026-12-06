package internal

import (
	"log/slog"
	"path/filepath"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	variable "github.com/yorukot/superfile/src/config"
	"github.com/yorukot/superfile/src/internal/common"
	"github.com/yorukot/superfile/src/internal/remote"
	"github.com/yorukot/superfile/src/internal/ui/notify"
	"github.com/yorukot/superfile/src/pkg/utils"
)

// Pin the current directory
func (m *model) pinnedDirectory() {
	loc := m.getFocusedFilePanel().Location
	name := filepath.Base(loc)
	if remote.IsPath(loc) {
		name = remote.Label(loc)
	}
	// The bookmarks pane is shown first, then the dialog asks for the name
	if m.focusPanel != sidebarFocus {
		m.focusOnSideBar()
	}
	m.typingModal.location = loc
	m.typingModal.pinLocation = loc
	m.typingModal.open = true
	m.typingModal.err = ""
	m.typingModal.textInput = common.GenerateNewFileTextInput()
	m.typingModal.textInput.Placeholder = "name of the bookmark"
	m.typingModal.textInput.SetValue(name)
	m.typingModal.nameSelectEnd = len([]rune(name))
	m.typingModal.nameSelected = true
	m.typingModal.textInput.SetCursor(m.typingModal.nameSelectEnd)
	m.firstTextInput = true
}

// confirmPinName pins the location with the typed name and shows the pinned pane
func (m *model) confirmPinName() {
	name := strings.TrimSpace(m.typingModal.textInput.Value())
	loc := m.typingModal.pinLocation
	m.cancelTypingModal()
	if err := m.sidebarModel.PinDirectory(loc, name); err != nil {
		slog.Error("Error while pinning directory", "error", err)
		return
	}
}

// Ask for confirmation before unpinning the directory selected in the sidebar
func (m *model) askUnpinSelected() {
	loc := m.sidebarModel.SelectedPinnedLocation()
	if loc == "" {
		return
	}
	m.pendingUnpin = loc
	m.pendingUnpinName, _ = m.sidebarModel.GetCurrentDirectory()
	m.notifyModel = notify.New(true, "Unpin directory",
		"Remove "+loc+" from pinned directories?", notify.UnpinAction)
}

func (m *model) confirmUnpin() {
	if m.pendingUnpin == "" {
		return
	}
	if err := m.sidebarModel.UnpinDirectory(m.pendingUnpin, m.pendingUnpinName); err != nil {
		slog.Error("Error while unpinning directory", "error", err)
	}
	m.pendingUnpin = ""
}

func (m *model) focusOnSideBar() {
	if common.Config.SidebarWidth == 0 || m.sidebarModel.NoActualDir() {
		return
	}
	if m.focusPanel == sidebarFocus {
		m.focusPanel = nonePanelFocus
		m.getFocusedFilePanel().IsFocused = true
	} else {
		m.focusPanel = sidebarFocus
		m.getFocusedFilePanel().IsFocused = false
	}
}

// focusFooterRegion focuses the process bar, metadata or clipboard pane and shows the footer permanently.
// Pressing the key again closes the pane: the footer is hidden permanently and the file panel is focused.
func (m *model) focusFooterRegion(region focusPanelType) tea.Cmd {
	if m.focusPanel == region {
		m.setRegionFocus(nonePanelFocus)
		m.footerPeek = false
		return m.setFooterShown(false)
	}
	m.footerPeek = false
	m.setRegionFocus(region)
	return m.setFooterShown(true)
}

// setFooterShown shows or hides the footer and saves the setting
func (m *model) setFooterShown(shown bool) tea.Cmd {
	if m.toggleFooter == shown {
		return nil
	}
	m.toggleFooter = shown
	if err := utils.WriteBoolFile(variable.ToggleFooter, shown); err != nil {
		slog.Error("Error while updating toggleFooter data", "error", err)
	}
	m.setHeightValues()
	return m.updateComponentDimensions()
}

// peekFooter shows a hidden footer, until the focus leaves it. It does not change the saved setting.
func (m *model) peekFooter() tea.Cmd {
	if m.toggleFooter {
		return nil
	}
	m.toggleFooter = true
	m.footerPeek = true
	m.setHeightValues()
	return m.updateComponentDimensions()
}

// endFooterPeek hides the footer shown by peekFooter once the focus is outside of it
func (m *model) endFooterPeek() tea.Cmd {
	if !m.footerPeek || m.terminalOpen || m.focusPanel == processBarFocus || m.focusPanel == metadataFocus ||
		m.focusPanel == clipboardFocus {
		return nil
	}
	m.footerPeek = false
	m.toggleFooter = false
	m.setHeightValues()
	return m.updateComponentDimensions()
}

// focusRegionAt focuses the region (sidebar, file panel, process bar or metadata)
// under the given screen cell, if any. Clicks are ignored while a modal is open.
func (m *model) focusRegionAt(x, y int) {
	if m.anyModalOpen() {
		return
	}
	mainPanelEnd := m.mainPanelHeight + common.BorderPadding
	if y >= mainPanelEnd {
		if m.toggleFooter && y < m.fullHeight-1 {
			m.focusFooterAt(x)
		}
		return
	}
	if m.sidebarVisible() {
		if x < m.sidebarModel.GetWidth() {
			m.setRegionFocus(sidebarFocus)
			return
		}
		x -= m.sidebarModel.GetWidth()
	}
	index := m.fileModel.PanelIndexAtX(x)
	if index < 0 {
		return
	}
	m.setRegionFocus(nonePanelFocus)
	m.fileModel.FocusPanel(index)
}

// focusFooterAt focuses the footer component at screen column x.
// The footer is laid out as clipboard, metadata and process bar.
func (m *model) focusFooterAt(x int) {
	clipboardEnd := m.clipboard.GetWidth()
	switch {
	case x < clipboardEnd:
		m.setRegionFocus(clipboardFocus)
	case x < clipboardEnd+m.fileMetaData.GetWidth():
		m.setRegionFocus(metadataFocus)
	default:
		m.setRegionFocus(processBarFocus)
	}
}

// setRegionFocus moves focus to the given region. nonePanelFocus means a file panel.
func (m *model) setRegionFocus(region focusPanelType) {
	m.focusPanel = region
	m.getFocusedFilePanel().IsFocused = region == nonePanelFocus
}

func (m *model) anyModalOpen() bool {
	return m.spfError.IsOpen() || m.helpMenu.IsOpen() || m.promptModal.IsOpen() ||
		m.zoxideModal.IsOpen() || m.editorPicker.IsOpen() || m.sortModal.IsOpen() ||
		m.notifyModel.IsOpen() || m.typingModal.open || m.regexRename != nil ||
		m.compress != nil || m.passwordPrompt != nil
}

// sidebarKey handles the keys while the bookmarks pane is focused. All the other keys are inactive.
func (m *model) sidebarKey(msg string) tea.Cmd {
	switch {
	case slices.Contains(common.Hotkeys.ListUp, msg):
		m.sidebarModel.ListUp()
	case slices.Contains(common.Hotkeys.ListDown, msg):
		m.sidebarModel.ListDown()
	case slices.Contains(common.Hotkeys.PageUp, msg):
		m.sidebarModel.SectionUp()
	case slices.Contains(common.Hotkeys.PageDown, msg):
		m.sidebarModel.SectionDown()
	case slices.Contains(common.Hotkeys.ListJumpUp, msg), msg == "K":
		m.sidebarModel.JumpUp()
	case slices.Contains(common.Hotkeys.ListJumpDown, msg), msg == "J":
		m.sidebarModel.JumpDown()
	case msg == "tab": //nolint:goconst // key name literal
		m.sidebarModel.SwitchColumn(1 - m.sidebarModel.Column())
	case msg == "esc": //nolint:goconst // key name literal
		m.focusOnSideBar()
	case slices.Contains(common.Hotkeys.ParentDirectory, msg) && msg != "backspace":
		m.sidebarModel.SwitchColumn(0)
	case slices.Contains(common.Hotkeys.Confirm, msg) && msg != "enter" && m.sidebarModel.SwitchColumn(1):
		// right and l first move to the column on the right
	case slices.Contains(common.Hotkeys.Confirm, msg):
		return m.sidebarSelectDirectory()
	case slices.Contains(common.Hotkeys.FilePanelItemRename, msg):
		m.sidebarModel.PinnedItemRename()
	case msg == sidebarDuplicateKey && m.sidebarModel.SelectedRemoteLocation() != "":
		m.sidebarDuplicateRemote()
	case msg == sidebarConnectKey:
		return m.sidebarConnectDialog()
	case slices.Contains(common.Hotkeys.DeleteItems, msg):
		if m.sidebarModel.SelectedDiskLocation() != "" {
			m.askUnmountSelected()
		} else {
			m.askUnpinSelected()
		}
	case m.sidebarModel.SelectShortcut(msg):
		return m.sidebarSelectDirectory()
	}
	return nil
}
