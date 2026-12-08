package internal

import (
	"errors"
	"log/slog"
	"slices"
	"strconv"
	"strings"

	"github.com/yorukot/superfile/src/internal/common"
	"github.com/yorukot/superfile/src/internal/remote"
	"github.com/yorukot/superfile/src/internal/ui/filemodel"
	"github.com/yorukot/superfile/src/internal/ui/filepanel"
	"github.com/yorukot/superfile/src/internal/ui/spferror"

	"github.com/yorukot/superfile/src/internal/ui/notify"
	"github.com/yorukot/superfile/src/internal/ui/processbar"

	tea "charm.land/bubbletea/v2"
)

// mainKey handles most of key commands in the regular state of the application. For
// keys that performs actions in multiple panels, like going up or down,
// check the state of model m and handle properly.
// TODO: This function has grown too big. It needs to be fixed, via major
// updates and fixes in key handling code
func (m *model) mainKey(msg string) tea.Cmd { //nolint: gocyclo,cyclop,funlen,gocognit,maintidx // See above
	switch {
	// If move up Key is pressed, check the current state and executes
	case slices.Contains(common.Hotkeys.ListUp, msg):
		switch m.focusPanel {
		case sidebarFocus:
			m.sidebarModel.ListUp()
		case processBarFocus:
			m.processBarModel.ListUp()
		case metadataFocus:
			m.fileMetaData.ListUp()
		case clipboardFocus:
			m.clipboard.ListUp()
		case nonePanelFocus:
			m.getFocusedFilePanel().ListUp()
		}

		// If move down Key is pressed, check the current state and executes
	case slices.Contains(common.Hotkeys.ListDown, msg):
		switch m.focusPanel {
		case sidebarFocus:
			m.sidebarModel.ListDown()
		case processBarFocus:
			m.processBarModel.ListDown()
		case metadataFocus:
			m.fileMetaData.ListDown()
		case clipboardFocus:
			m.clipboard.ListDown()
		case nonePanelFocus:
			m.getFocusedFilePanel().ListDown()
		}

	case slices.Contains(common.Hotkeys.ListJumpUp, msg):
		switch m.focusPanel {
		case nonePanelFocus:
			m.getFocusedFilePanel().JumpUp()
		case sidebarFocus:
			m.sidebarModel.JumpUp()
		case processBarFocus, metadataFocus, clipboardFocus:
		}

	case slices.Contains(common.Hotkeys.ListJumpDown, msg):
		switch m.focusPanel {
		case nonePanelFocus:
			m.getFocusedFilePanel().JumpDown()
		case sidebarFocus:
			m.sidebarModel.JumpDown()
		case processBarFocus, metadataFocus, clipboardFocus:
		}

	case slices.Contains(common.Hotkeys.PageUp, msg):
		switch m.focusPanel {
		case metadataFocus:
			m.fileMetaData.PgUp()
		case nonePanelFocus:
			m.getFocusedFilePanel().PgUp()
		case sidebarFocus:
			m.sidebarModel.SectionUp()
		case processBarFocus, clipboardFocus:
			// These have no page scrolling.
		}

	case slices.Contains(common.Hotkeys.PageDown, msg):
		switch m.focusPanel {
		case metadataFocus:
			m.fileMetaData.PgDown()
		case nonePanelFocus:
			m.getFocusedFilePanel().PgDown()
		case sidebarFocus:
			m.sidebarModel.SectionDown()
		case processBarFocus, clipboardFocus:
			// These have no page scrolling.
		}

	case m.focusPanel == nonePanelFocus && m.panelNumberKey(msg):

	case slices.Contains(common.Hotkeys.NextFilePanel, msg):
		switch m.focusPanel {
		case nonePanelFocus:
			m.fileModel.NextFilePanel()
		case processBarFocus, metadataFocus, clipboardFocus:
			m.setRegionFocus(nonePanelFocus)
		case sidebarFocus:
			m.focusOnSideBar()
		}

	case slices.Contains(common.Hotkeys.PreviousFilePanel, msg):
		if m.focusPanel == nonePanelFocus {
			m.fileModel.PreviousFilePanel()
		}

	case slices.Contains(common.Hotkeys.CloseFilePanel, msg):
		cmd, err := m.fileModel.CloseFilePanel()
		if err != nil && !errors.Is(err, filemodel.ErrMinimumPanelCount) {
			slog.Error("unexpected error while closing new panel", "error", err)
		}
		return cmd
	case slices.Contains(common.Hotkeys.CloseOtherPanels, msg):
		return m.fileModel.CloseOtherPanels()
	case slices.Contains(common.Hotkeys.CreateNewFilePanel, msg):
		cmd, err := m.createNewFilePanelAfterCurrent(m.getFocusedFilePanel().Location)
		if err != nil && !errors.Is(err, filemodel.ErrMaximumPanelCount) {
			slog.Error("unexpected error while creating new panel", "error", err)
		}
		return cmd
	case slices.Contains(common.Hotkeys.SplitFilePanel, msg):
		cmd, err := m.splitPanel()
		if err != nil && !errors.Is(err, filemodel.ErrMaximumPanelCount) {
			slog.Error("unexpected error while splitting panel", "error", err)
		}
		return cmd
	case slices.Contains(common.Hotkeys.SyncPanelsToCurrentDir, msg):
		return m.syncPanelsToCurrentDir()
	case slices.Contains(common.Hotkeys.OpenDirInLeftPanel, msg):
		return m.openDirInAdjacentPanel(-1)
	case slices.Contains(common.Hotkeys.OpenDirInRightPanel, msg):
		return m.openDirInAdjacentPanel(1)
	case slices.Contains(common.Hotkeys.ToggleFilePreviewPanel, msg):
		if remote.IsPath(m.getFocusedFilePanel().Location) {
			m.showNotify("Preview is not available for remote files",
				"Select a file and press "+strings.Join(common.Hotkeys.ViewFile[:1], "")+" to view it", notify.NoAction)
			return nil
		}
		return m.fileModel.ToggleFilePreviewPanel()

	case slices.Contains(common.Hotkeys.FocusOnSidebar, msg):
		m.focusOnSideBar()

	case slices.Contains(common.Hotkeys.FocusOnProcessBar, msg):
		return m.focusFooterRegion(processBarFocus)

	case slices.Contains(common.Hotkeys.FocusOnMetaData, msg):
		return m.focusFooterRegion(metadataFocus)

	case slices.Contains(common.Hotkeys.GitMenu, msg):
		m.openGitMenu()

	case slices.Contains(common.Hotkeys.FocusOnClipboard, msg):
		return m.focusFooterRegion(clipboardFocus)

	case slices.Contains(common.Hotkeys.AddToClipboard, msg):
		m.addToClipboard()

	case slices.Contains(common.Hotkeys.PasteItems, msg):
		return m.getPasteItemCmd()

	case slices.Contains(common.Hotkeys.FilePanelItemCreate, msg):
		m.panelCreateNewFile()
	case slices.Contains(common.Hotkeys.FilePanelDirCreate, msg):
		m.panelCreateNewDir()
	case m.focusPanel == nonePanelFocus && slices.Contains(common.Hotkeys.CopyToNextPanel, msg):
		m.askTransferToNextPanel(false)
	case m.focusPanel == nonePanelFocus && slices.Contains(common.Hotkeys.MoveToNextPanel, msg):
		m.askTransferToNextPanel(true)
	case slices.Contains(common.Hotkeys.PinnedDirectory, msg):
		m.pinnedDirectory()

	case slices.Contains(common.Hotkeys.ToggleDotFile, msg):
		m.toggleDotFileController()

	case slices.Contains(common.Hotkeys.CreateSymlink, msg):
		m.startSymlink()

	case slices.Contains(common.Hotkeys.ToggleSuffixes, msg):
		common.CycleSuffixMode()
		saveSuffixMode()

	case slices.Contains(common.Hotkeys.ToggleFooter, msg):
		return m.toggleFooterController()

	case slices.Contains(common.Hotkeys.ToggleTerminal, msg):
		return m.terminalFromFiles(false, msg)

	case slices.Contains(common.Hotkeys.ToggleTerminalLarge, msg):
		return m.terminalFromFiles(true, msg)

	case slices.Contains(common.Hotkeys.BackupItem, msg):
		return m.backupOrRestore()
	case slices.Contains(common.Hotkeys.ExtractFile, msg):
		return m.getExtractFileCmd()

	case slices.Contains(common.Hotkeys.CompressFile, msg):
		return m.getCompressSelectedFilesCmd()

	case slices.Contains(common.Hotkeys.OpenSPFPrompt, msg):
		m.promptModal.Open()
		m.firstTextInput = true
	case slices.Contains(common.Hotkeys.Refresh, msg):
		remote.Invalidate()
		m.fileModel.UpdateFilePanelsIfNeeded(true)
		m.fileMetaData.SetBlank()
	case slices.Contains(common.Hotkeys.OpenKeyboardMap, msg):
		return openKeyboardMap()
	case slices.Contains(common.Hotkeys.OpenRemote, msg):
		return m.openRemoteModal(remote.Host{}, "", "")
	case slices.Contains(common.Hotkeys.OpenZoxide, msg):
		return m.zoxideModal.Open()

	case slices.Contains(common.Hotkeys.OpenHelpMenu, msg):
		m.helpMenu.Open()

	case slices.Contains(common.Hotkeys.OpenSortOptionsMenu, msg):
		m.sortModal.Open(m.getFocusedFilePanel().SortKind)

	case slices.Contains(common.Hotkeys.ToggleReverseSort, msg):
		m.getFocusedFilePanel().ToggleReverseSort()

	case slices.Contains(common.Hotkeys.OpenFileWithEditor, msg):
		return m.openFileWithEditor()

	case slices.Contains(common.Hotkeys.OpenWithEditor, msg):
		return m.openWithEditor()

	case slices.Contains(common.Hotkeys.ChooseColumnProperty, msg):
		m.openPropertyPicker()

	case slices.Contains(common.Hotkeys.GenerateProducts, msg):
		m.openProductPicker()

	case slices.Contains(common.Hotkeys.GenerateThumbnails, msg):
		return m.generateThumbnails()

	case slices.Contains(common.Hotkeys.OpenDocker, msg):
		m.openDockerPicker()

	case slices.Contains(common.Hotkeys.RestoreTrash, msg):
		m.openTrashPicker()

	case slices.Contains(common.Hotkeys.ShowExif, msg):
		m.showExif()

	case slices.Contains(common.Hotkeys.DiffFiles, msg):
		return m.diffSelected()

	case slices.Contains(common.Hotkeys.FilterPanel, msg):
		m.openFilterInput()

	case slices.Contains(common.Hotkeys.ToggleGitIgnored, msg):
		panel := m.getFocusedFilePanel()
		panel.NextIgnoredMode()
		m.fileModel.UpdateFilePanelsIfNeeded(true)

	case slices.Contains(common.Hotkeys.ClearFilter, msg):
		m.getFocusedFilePanel().SetFilter("")
		m.fileModel.UpdateFilePanelsIfNeeded(true)

	case slices.Contains(common.Hotkeys.DiffFilesTerminal, msg):
		return m.diffSelectedTerminal()

	case slices.Contains(common.Hotkeys.VerifyFile, msg):
		return m.verifyFocused()

	case slices.Contains(common.Hotkeys.ViewFile, msg):
		return m.viewFile()

	case slices.Contains(common.Hotkeys.ServeHTML, msg):
		return m.serveHTML()

	case slices.Contains(common.Hotkeys.OpenCurrentDirectoryWithEditor, msg):
		return m.openDirectoryWithEditor()

	default:
		return m.normalAndBrowserModeKey(msg)
	}

	return nil
}

func (m *model) normalAndBrowserModeKey(msg string) tea.Cmd {
	// if not focus on the filepanel return
	if !m.getFocusedFilePanel().IsFocused {
		return m.unfocusedFilePanelKey(msg)
	}
	if m.filePanelSelectionKey(msg) {
		return nil
	}
	// Check if in the select mode and focusOn filepanel
	if m.getFocusedFilePanel().PanelMode == filepanel.SelectMode {
		return m.filePanelSelectModeKey(msg)
	}

	return m.filePanelNormalModeKey(msg)
}

// Selection actions work in both normal and select mode. Returns true if handled.
func (m *model) filePanelSelectionKey(msg string) bool {
	panel := m.getFocusedFilePanel()
	switch {
	case slices.Contains(common.Hotkeys.FilePanelSelectAllItem, msg):
		panel.SelectAllItem()
	case slices.Contains(common.Hotkeys.FilePanelToggleSelectItem, msg):
		panel.ToggleSelectFocusedItem()
	case slices.Contains(common.Hotkeys.FilePanelToggleSelectItemNext, msg):
		panel.ToggleSelectFocusedItem()
		panel.ListDown()
	default:
		return false
	}
	return true
}

// metadataKey selects a permission bit with the left and right keys, and toggles it with space
func (m *model) metadataKey(msg string) {
	switch {
	case msg == "left":
		m.fileMetaData.MovePermissionSelection(-1)
	case msg == "right":
		m.fileMetaData.MovePermissionSelection(1)
	case isSpaceKey(msg):
		if _, err := m.fileMetaData.TogglePermission(); err != nil {
			slog.Error("Error while toggling permission", "error", err)
		}
		// Reload the file panels, so that colors and permission columns reflect the change
		m.fileModel.UpdateFilePanelsIfNeeded(true)
	}
}

func (m *model) unfocusedFilePanelKey(msg string) tea.Cmd {
	if m.focusPanel == metadataFocus {
		m.metadataKey(msg)
		return nil
	}
	if m.focusPanel == processBarFocus {
		m.processBarKey(msg)
		return nil
	}
	if m.focusPanel == clipboardFocus {
		m.clipboardKey(msg)
		return nil
	}
	if m.focusPanel != sidebarFocus {
		return nil
	}

	var cmd tea.Cmd
	if slices.Contains(common.Hotkeys.Confirm, msg) {
		cmd = m.sidebarSelectDirectory()
	}
	if slices.Contains(common.Hotkeys.FilePanelItemRename, msg) {
		m.sidebarModel.PinnedItemRename()
	}
	if slices.Contains(common.Hotkeys.DeleteItems, msg) {
		if m.sidebarModel.SelectedDiskLocation() != "" {
			m.askUnmountSelected()
		} else {
			m.askUnpinSelected()
		}
	}
	return cmd
}

// clipboardKey removes the item under the cursor, or toggles the clipboard between copy and cut with x
func (m *model) clipboardKey(msg string) {
	switch {
	case slices.Contains(common.Hotkeys.RemoveFromClipboard, msg):
		m.clipboard.RemoveSelected()
	case msg == "x":
		m.clipboard.SetCut(!m.clipboard.IsCut())
	}
}

// addToClipboard adds the selected items, or the item under the cursor, keeping the current clipboard content
func (m *model) addToClipboard() {
	panel := m.getFocusedFilePanel()
	if m.focusPanel != nonePanelFocus || panel.Empty() {
		return
	}
	if panel.SelectedCount() > 0 {
		m.clipboard.AddUnique(panel.GetSelectedLocationsSortedAsVisible()...)
		return
	}
	m.clipboard.AddUnique(panel.GetFocusedItem().Location)
}

// processBarKey shows the details of the selected process, or stops it
func (m *model) processBarKey(msg string) {
	switch {
	case slices.Contains(common.Hotkeys.Confirm, msg):
		if p, ok := m.processBarModel.SelectedProcess(); ok {
			m.showNotify("Process details", p.Details(), notify.NoAction)
			m.notifyModel.SetWide()
		}
	case slices.Contains(common.Hotkeys.CutItems, msg):
		if p, ok := m.processBarModel.SelectedProcess(); ok && p.State == processbar.InOperation {
			if !m.processBarModel.CancelSelected() {
				m.showNotify("Cannot cancel", p.Operation.GetName()+" cannot be stopped once started",
					notify.NoAction)
			}
		}
	}
}

func (m *model) filePanelSelectModeKey(msg string) tea.Cmd {
	panel := m.getFocusedFilePanel()

	switch {
	case slices.Contains(common.Hotkeys.Confirm, msg):
		panel.ResetSelected()
		return m.enterPanel()
	case slices.Contains(common.Hotkeys.ParentDirectory, msg):
		panel.ResetSelected()
		m.parentDirectory()
	case slices.Contains(common.Hotkeys.HomeDirectory, msg):
		panel.ResetSelected()
		m.homeDirectory()
	case slices.Contains(common.Hotkeys.FilePanelSelectModeItemsSelectUp, msg):
		panel.ItemSelectUp()
	case slices.Contains(common.Hotkeys.FilePanelSelectModeItemsSelectDown, msg):
		panel.ItemSelectDown()
	case slices.Contains(common.Hotkeys.DeleteItems, msg):
		return m.getDeleteTriggerCmd(false)
	case slices.Contains(common.Hotkeys.PermanentlyDeleteItems, msg):
		return m.getDeleteTriggerCmd(true)
	case slices.Contains(common.Hotkeys.CopyItems, msg):
		m.copyMultipleItem(false)
	case slices.Contains(common.Hotkeys.CutItems, msg):
		m.copyMultipleItem(true)
	case slices.Contains(common.Hotkeys.FilePanelItemRename, msg):
		if panel.SelectedCount() > 1 {
			return m.startBulkRename()
		}
		m.panelItemRename()
	case slices.Contains(common.Hotkeys.FilePanelItemRenameCase, msg):
		m.openRenameDialog()
	case slices.Contains(common.Hotkeys.SearchBar, msg):
		m.searchBarFocus()
	case slices.Contains(common.Hotkeys.CopyPath, msg):
		m.copyPath()
	}
	return nil
}

func (m *model) filePanelNormalModeKey(msg string) tea.Cmd {
	switch {
	case slices.Contains(common.Hotkeys.Confirm, msg):
		return m.enterPanel()
	case slices.Contains(common.Hotkeys.ParentDirectory, msg):
		m.parentDirectory()
	case slices.Contains(common.Hotkeys.HomeDirectory, msg):
		m.homeDirectory()
	case slices.Contains(common.Hotkeys.DeleteItems, msg):
		return m.getDeleteTriggerCmd(false)
	case slices.Contains(common.Hotkeys.PermanentlyDeleteItems, msg):
		return m.getDeleteTriggerCmd(true)
	case slices.Contains(common.Hotkeys.CopyItems, msg):
		m.copySingleItem(false)
	case slices.Contains(common.Hotkeys.CutItems, msg):
		m.copySingleItem(true)
	case slices.Contains(common.Hotkeys.FilePanelItemRename, msg):
		m.panelItemRename()
	case slices.Contains(common.Hotkeys.FilePanelItemRenameCase, msg):
		m.openRenameDialog()
	case slices.Contains(common.Hotkeys.SearchBar, msg):
		m.searchBarFocus()
	case slices.Contains(common.Hotkeys.CopyPath, msg):
		m.copyPath()
	}
	return nil
}

// Check the hotkey to cancel operation or create file
func (m *model) typingModalOpenKey(msg string) tea.Cmd {
	switch {
	case slices.Contains(common.Hotkeys.CancelTyping, msg):
		m.cancelTypingModal()
	case slices.Contains(common.Hotkeys.ConfirmTyping, msg):
		if m.typingModal.pinLocation != "" {
			m.confirmPinName()
			return nil
		}
		if m.typingModal.git != nil {
			return m.confirmGitInput()
		}
		if m.typingModal.filter {
			m.confirmFilterInput()
			return nil
		}
		if m.typingModal.md5Sources != nil {
			return m.confirmMD5Name()
		}
		return m.getCreateCmd()
	}
	return nil
}

// Space confirms dialogs that have no text input
func isSpaceKey(msg string) bool {
	return msg == "space" || msg == " "
}

func isCancelKey(msg string) bool {
	return slices.Contains(common.Hotkeys.CancelTyping, msg) || slices.Contains(common.Hotkeys.QuitKeys(), msg)
}

func (m *model) notifyModelOpenKey(msg string) tea.Cmd {
	if m.notifyModel.GetConfirmAction() == notify.SymlinkAction {
		return m.symlinkChoiceKey(msg)
	}
	if m.notifyModel.GetConfirmAction() == notify.TransferChoiceAction {
		return m.transferChoiceKey(msg)
	}
	if a := m.notifyModel.GetConfirmAction(); a == notify.OverwriteAction || a == notify.OverwriteDirAction {
		return m.overwriteChoiceKey(msg)
	}
	if m.notifyModel.GetConfirmAction() == notify.CopyPathAction {
		return m.copyPathChoiceKey(msg)
	}
	if m.notifyModel.GetConfirmAction() == notify.GitAction {
		return m.gitChoiceKey(msg)
	}
	isCancel := slices.Contains(common.Hotkeys.CancelTyping, msg) || slices.Contains(common.Hotkeys.QuitKeys(), msg)
	isConfirm := slices.Contains(common.Hotkeys.ConfirmTyping, msg) || isSpaceKey(msg)

	if !isCancel && !isConfirm {
		slog.Warn("Invalid keypress in notifyModel", "msg", msg)
		return nil
	}
	m.notifyModel.Close()
	action := m.notifyModel.GetConfirmAction()
	if isCancel {
		return m.handleNotifyModelCancel(action)
	}
	return m.handleNotifyModelConfirm(action)
}

func (m *model) handleNotifyModelCancel(action notify.ConfirmActionType) tea.Cmd {
	switch action {
	case notify.RenameAction:
		m.cancelRename()
	case notify.BulkRenameAction:
		m.bulkRename = nil
	case notify.TransferAction:
		m.pendingTransfer = nil
	case notify.BulkRenameRetryAction:
		return m.reopenBulkRenameEditor()
	case notify.QuitAction:
		m.modelQuitState = notQuitting
	case notify.UnpinAction:
		m.pendingUnpin = ""
	case notify.UnmountAction:
		m.pendingUnmount = ""
	case notify.RestoreBackupAction:
		m.pendingRestoreItem = nil
	case notify.GitConfirmAction:
		m.pendingGit = nil
	case notify.DeleteAction, notify.NoAction, notify.PermanentDeleteAction, notify.SymlinkAction,
		notify.TransferChoiceAction, notify.CopyPathAction, notify.GitAction, notify.OverwriteAction,
		notify.OverwriteDirAction:
		// Do nothing
	default:
		slog.Error("Unknown type of action", "action", action)
	}
	return nil
}

func (m *model) handleNotifyModelConfirm(action notify.ConfirmActionType) tea.Cmd {
	switch action {
	case notify.DeleteAction:
		return m.getDeleteCmd(false)
	case notify.PermanentDeleteAction:
		return m.getDeleteCmd(true)
	case notify.RenameAction:
		return m.confirmRename()
	case notify.BulkRenameAction:
		m.applyBulkRename()
	case notify.TransferAction:
		return m.confirmTransfer()
	case notify.BulkRenameRetryAction:
		return m.reopenBulkRenameEditor()
	case notify.QuitAction:
		m.modelQuitState = quitConfirmationReceived
	case notify.UnpinAction:
		m.confirmUnpin()
	case notify.UnmountAction:
		return m.confirmUnmount()
	case notify.RestoreBackupAction:
		return m.confirmRestore()
	case notify.GitConfirmAction:
		return m.confirmGitPending()
	case notify.NoAction, notify.SymlinkAction, notify.TransferChoiceAction, notify.CopyPathAction, notify.GitAction,
		notify.OverwriteAction, notify.OverwriteDirAction:
		// Ignore
	default:
		slog.Error("Unknown type of action", "action", action)
	}
	return nil
}

func (m *model) spfErrorModelOpenKey(msg string) tea.Cmd {
	isAbort := slices.Contains(spferror.KeyAbort(), msg)
	isSkip := slices.Contains(spferror.KeySkip(), msg) || isSpaceKey(msg)

	if !isAbort && !isSkip {
		slog.Warn("Invalid keypress in spfErrorModel", "msg", msg)
		return nil
	}
	defer func() {
		slog.Debug("Unlock mutex for modal error window")
		m.mutexErrorModal.Unlock()
	}()
	state := m.spfError.Close()
	if state == nil {
		return nil
	}
	reqID := m.nextIoReqCnt()
	if isSkip {
		return func() tea.Msg { return state.Skip(m.runFileProcessor, reqID) }
	}
	return func() tea.Msg { return state.Abort(m.runFileProcessor, reqID) }
}

// Handles key inputs inside sort options menu
func (m *model) sortOptionsKey(msg string) {
	switch {
	case slices.Contains(common.Hotkeys.OpenSortOptionsMenu, msg):
		m.sortModal.Close()
	case slices.Contains(common.Hotkeys.QuitKeys(), msg):
		m.sortModal.Close()
	case slices.Contains(common.Hotkeys.Confirm, msg), isSpaceKey(msg):
		m.confirmSortOptions()
	case slices.Contains(common.Hotkeys.ListUp, msg):
		m.sortModal.ListUp()
	case slices.Contains(common.Hotkeys.ListDown, msg):
		m.sortModal.ListDown()
	default:
		if n, err := strconv.Atoi(msg); err == nil && m.sortModal.SelectNumber(n) {
			m.confirmSortOptions()
		}
	}
}

// Handles key inputs inside the editor picker
func (m *model) editorPickerKey(msg string) tea.Cmd {
	if m.exifMapKey(msg) {
		return nil
	}
	return m.listPickerKey(msg)
}

func (m *model) listPickerKey(msg string) tea.Cmd {
	if m.pickerPurpose == pickStage && (isSpaceKey(msg) || msg == "a" || msg == "n") {
		return m.gitStagingKey(msg)
	}
	if m.pickerPurpose == pickBranch && m.gitBranchFilterKey(msg) {
		return nil
	}
	switch {
	case (m.pickerPurpose == pickBranch || m.pickerPurpose == pickLog) && slices.Contains(common.Hotkeys.ListJumpUp, msg):
		m.editorPicker.Cursor = max(m.editorPicker.Cursor-common.Config.JumpScrollSize, 0)
	case (m.pickerPurpose == pickBranch || m.pickerPurpose == pickLog) && slices.Contains(common.Hotkeys.ListJumpDown, msg):
		m.editorPicker.Cursor = max(
			min(m.editorPicker.Cursor+common.Config.JumpScrollSize, len(m.editorPicker.Items)-1),
			0,
		)
	case slices.Contains(common.Hotkeys.QuitKeys(), msg), slices.Contains(common.Hotkeys.OpenWithEditor, msg),
		slices.Contains(common.Hotkeys.ChooseColumnProperty, msg), slices.Contains(common.Hotkeys.GenerateProducts, msg),
		slices.Contains(common.Hotkeys.OpenDocker, msg), slices.Contains(common.Hotkeys.RestoreTrash, msg),
		slices.Contains(common.Hotkeys.ShowExif, msg):
		m.editorPicker.Close()
	case slices.Contains(common.Hotkeys.Confirm, msg), isSpaceKey(msg):
		return m.confirmEditorPicker()
	case slices.Contains(common.Hotkeys.ListUp, msg):
		m.editorPicker.ListUp()
	case slices.Contains(common.Hotkeys.ListDown, msg):
		m.editorPicker.ListDown()
	case slices.Contains(common.Hotkeys.PageUp, msg):
		m.editorPicker.PageUp()
	case slices.Contains(common.Hotkeys.PageDown, msg):
		m.editorPicker.PageDown()
	default:
		if m.editorPicker.Side != nil {
			break
		}
		if m.editorPicker.Highlight {
			if m.editorPicker.SelectLabel(msg) {
				return m.confirmEditorPicker()
			}
			break
		}
		if n, err := strconv.Atoi(msg); err == nil && m.editorPicker.SelectNumber(n) {
			return m.confirmEditorPicker()
		}
	}
	return nil
}

func (m *model) renamingKey(msg string) tea.Cmd {
	switch {
	case slices.Contains(common.Hotkeys.CancelTyping, msg):
		m.cancelRename()
	case slices.Contains(common.Hotkeys.ConfirmTyping, msg):
		if m.IsRenamingConflicting() {
			return m.warnModalForRenaming()
		}
		return m.confirmRename()
	}

	return nil
}

func (m *model) sidebarRenamingKey(msg string) {
	switch {
	case slices.Contains(common.Hotkeys.CancelTyping, msg):
		m.sidebarModel.CancelSidebarRename()
	case slices.Contains(common.Hotkeys.ConfirmTyping, msg):
		m.sidebarModel.ConfirmSidebarRename()
	}
}

// Check the key input and cancel or confirms the search
func (m *model) focusOnSearchbarKey(msg string) {
	switch {
	case slices.Contains(common.Hotkeys.CancelTyping, msg):
		m.cancelSearch()
	case slices.Contains(common.Hotkeys.ConfirmTyping, msg):
		m.confirmSearch()
	}
}
