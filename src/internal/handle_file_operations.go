package internal

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/yorukot/superfile/src/internal/editors"
	"github.com/yorukot/superfile/src/internal/ui/helpmenu"
	"github.com/yorukot/superfile/src/internal/ui/keyboardmap"
	"github.com/yorukot/superfile/src/internal/ui/metadata"
	"github.com/yorukot/superfile/src/internal/ui/viewer"

	variable "github.com/yorukot/superfile/src/config"
	"github.com/yorukot/superfile/src/internal/trash"
	"github.com/yorukot/superfile/src/internal/ui/filepanel"
	"github.com/yorukot/superfile/src/internal/ui/spferror"
	"github.com/yorukot/superfile/src/pkg/utils"

	"github.com/yorukot/superfile/src/internal/archive"
	"github.com/yorukot/superfile/src/internal/common"
	"github.com/yorukot/superfile/src/internal/remote"
	"github.com/yorukot/superfile/src/internal/ui/notify"
	"github.com/yorukot/superfile/src/internal/ui/processbar"

	tea "charm.land/bubbletea/v2"

	"github.com/atotto/clipboard"
)

// Processes any standard (f.e. deletion) operation with a list of files
func (m *model) runFileProcessor(processor processbar.FileListProcessor,
	finalizer processbar.ProcessFinalizer,
	items []string,
	reqID int,
) tea.Msg {
	slog.Debug("Lock mutex for modal error window")
	m.mutexErrorModal.Lock()
	result, toDo := processor(items)
	if result.State == processbar.Failed && len(toDo) > 0 {
		// we unlock mutexErrorModal on dispatch SpfErrorModalUpdateMsg
		errorModel := spferror.New(true,
			"Error",
			result.ErrorMsg, spferror.NewFileListError(toDo, processor, finalizer))
		return NewSpfErrorModalMsg(errorModel, reqID)
	}
	slog.Debug("Unlock mutex for modal error window")
	m.mutexErrorModal.Unlock()
	return finalizer(result.State, reqID)
}

func markCancelled(process *processbar.Process) {
	process.State = processbar.Cancelled
	process.ErrorMsg = processbar.ErrCancelled.Error()
}

// finishProcess marks a process that was not failed or cancelled as successful, and reports the end
func finishProcess(process *processbar.Process, processBarModel *processbar.Model) {
	if process.State == processbar.InOperation {
		process.State = processbar.Successful
	}
	if process.State != processbar.Failed {
		markProcessDone(*process, processBarModel)
	}
}

func markProcessDone(process processbar.Process, processBarModel *processbar.Model) {
	process.DoneTime = time.Now()
	err := processBarModel.SendUpdateProcessMsg(process, true)
	if err != nil {
		slog.Error("Failed to send final delete operation update", "error", err)
	}
}

func formatFileError(filePath string, err error) string {
	var e *os.LinkError
	if errors.As(err, &e) {
		return fmt.Sprintf("Deleting %s: \n%s", filePath, e.Err.Error())
	}
	return err.Error()
}

// Create a file in the currently focus file panel
// TODO: Fix it. It doesn't creates a new file. It just opens a file model,
// that allows you to create a file. Actual creation happens here - createItem() in handle_modal.go
func (m *model) panelCreateNewFile() {
	panel := m.getFocusedFilePanel()

	m.typingModal.location = panel.Location
	m.typingModal.open = true
	m.typingModal.textInput = common.GenerateNewFileTextInput()
	m.firstTextInput = true
}

// Open the typing modal prefilled with a trailing separator, so that a folder is created
func (m *model) panelCreateNewDir() {
	m.panelCreateNewFile()
	m.typingModal.textInput.SetValue(string(filepath.Separator))
	m.typingModal.textInput.SetCursor(0)
}

// TODO : This function does not needs the entire model. Only pass the panel object
func (m *model) IsRenamingConflicting() bool {
	// TODO : Replace this with m.getCurrentFilePanel() everywhere
	panel := m.getFocusedFilePanel()
	if panel.ElemCount() == 0 {
		slog.Error("IsRenamingConflicting() being called on empty panel")
		return false
	}
	oldPath := panel.GetFocusedItem().Location
	newPath := filepath.Join(panel.Location, panel.Rename.Value())

	if oldPath == newPath {
		return false
	}

	_, err := statPathNow(newPath)
	return err == nil
}

// TODO: Remove channel messaging and use tea.Cmd
func (m *model) warnModalForRenaming() tea.Cmd {
	reqID := m.nextIoReqCnt()
	slog.Debug("Submitting rename notify model request", "reqID", reqID)
	res := func() tea.Msg {
		notifyModel := notify.New(true,
			common.SameRenameWarnTitle,
			common.SameRenameWarnContent,
			notify.RenameAction)
		return NewNotifyModalMsg(notifyModel, reqID)
	}
	return res
}

// renameSelectionEnd returns the rune index where the base name ends. Every suffix
// (f.e. .tar.gz) is excluded. A leading dot belongs to the base name, and a dot
// followed by text that contains a space is part of the base name.
func renameSelectionEnd(name string, isDir bool) int {
	runes := []rune(name)
	if isDir {
		return len(runes)
	}
	for i := 1; i < len(runes); i++ {
		if runes[i] == '.' && !slices.Contains(runes[i+1:], ' ') {
			return i
		}
	}
	return len(runes)
}

// Rename file where the cusror is located
// TODO: Fix this. It doesn't do any rename, just opens the rename text input
// Actual rename happens at confirmRename() in handle_modal.go
func (m *model) panelItemRename() {
	panel := m.getFocusedFilePanel()
	if panel.Empty() || filepanel.IsParentLocation(panel.GetFocusedItem().Location) {
		return
	}

	cursorPos := renameSelectionEnd(panel.GetFocusedItem().Name, panel.GetFocusedItem().Directory)

	m.fileModel.Renaming = true
	panel.Renaming = true
	panel.RenameSelected = true
	panel.RenameSelectEnd = cursorPos
	m.firstTextInput = true
	// TODO: Don't re-create a new model on each rename. Don't create
	// unnecessary gargage for collection. Reuse the existing model.
	// Maintain its state, dimensions. Update its cursor and text when needed
	panel.Rename = common.GenerateRenameTextInput(
		m.fileModel.SinglePanelWidth-common.InnerPadding,
		cursorPos,
		panel.GetFocusedItem().Name)
}

func (m *model) getDeleteCmd(permDelete bool) tea.Cmd {
	panel := m.getFocusedFilePanel()
	if panel.Empty() {
		return nil
	}

	var items []string
	if panel.PanelMode == filepanel.SelectMode {
		items = panel.GetSelectedLocationsSortedAsVisible()
	} else {
		items = []string{panel.GetFocusedItem().Location}
	}

	useTrash := m.hasTrash && trash.Available(panel.Location) && !archive.IsLocation(panel.Location) &&
		!remote.IsPath(panel.Location) && !permDelete

	reqID := m.nextIoReqCnt()
	slog.Debug("Submitting delete request", "id", reqID, "items cnt", len(items))
	return func() tea.Msg {
		return m.deleteOperation(&m.processBarModel, items, useTrash, reqID)
	}
}

func (m *model) deleteOperation(processBarModel *processbar.Model, items []string, useTrash bool, reqID int) tea.Msg {
	if len(items) == 0 {
		return NewDeleteOperationMsg(processbar.Cancelled, reqID)
	}
	p, err := processBarModel.SendAddProcessMsgWithDetails(filepath.Base(items[0]), processbar.OpDelete,
		len(items), items, "", true)
	if err != nil {
		slog.Error("Cannot spawn a new process", "error", err)
		return NewDeleteOperationMsg(processbar.Failed, reqID)
	}
	finalizer := func(state processbar.ProcessState, reqID int) tea.Msg { return NewDeleteOperationMsg(state, reqID) }
	processor := makeDeleteProcessor(p, processBarModel, useTrash)
	msg := m.runFileProcessor(processor, finalizer, items, reqID)
	return msg
}

func makeDeleteProcessor(process processbar.Process,
	processBarModel *processbar.Model,
	useTrash bool) processbar.FileListProcessor {
	processorFunction := func(items []string) (processbar.Process, []string) {
		notProcessed := make([]string, 0)
		if len(items) == 0 {
			markProcessDone(process, processBarModel)
			return process, notProcessed
		}
		deleteFunc := os.RemoveAll
		if useTrash {
			deleteFunc = func(item string) error {
				_, err := trash.Move(item)
				return err
			}
		}
		for i, item := range items {
			if processBarModel.IsCancelRequested(process.ID) {
				markCancelled(&process)
				break
			}
			var err error
			if remote.IsPath(item) { //nolint:gocritic // readability
				err = remote.RemoveAll(item)
			} else if archive.Contains(item) {
				err = archive.Delete([]string{item})
			} else {
				err = deleteFunc(item)
			}
			if err != nil {
				process.State = processbar.Failed
				slog.Error("Error in delete operation", "item", item, "useTrash", useTrash, "error", err)
				process.ErrorMsg = formatFileError(item, err)
				notProcessed = items[i:]
				break
			}
			process.CurrentFile = filepath.Base(item)
			process.Done++
			processBarModel.TrySendingUpdateProcessMsg(process)
		}

		finishProcess(&process, processBarModel)
		return process, notProcessed
	}
	return processorFunction
}

func (m *model) getDeleteTriggerCmd(deletePermanent bool) tea.Cmd {
	panel := m.getFocusedFilePanel()
	if (panel.PanelMode == filepanel.SelectMode && panel.SelectedCount() == 0) ||
		(panel.PanelMode == filepanel.BrowserMode && panel.Empty()) {
		return nil
	}

	reqID := m.nextIoReqCnt()

	return func() tea.Msg {
		title := common.TrashWarnTitle
		content := common.TrashWarnContent
		action := notify.DeleteAction

		if !m.hasTrash || !trash.Available(panel.Location) && !archive.IsLocation(panel.Location) ||
			remote.IsPath(panel.Location) || deletePermanent {
			title = common.PermanentDeleteWarnTitle
			content = common.PermanentDeleteWarnContent
			action = notify.PermanentDeleteAction
		}
		return NewNotifyModalMsg(notify.New(true, title, content, action), reqID)
	}
}

// Copy directory or file's path to superfile's clipboard
// set cut to true/false accordingly
func (m *model) copySingleItem(cut bool) {
	panel := m.getFocusedFilePanel()
	m.clipboard.Reset(cut)
	if panel.Empty() {
		return
	}
	slog.Debug("handle_file_operations.copySingleItem", "cut", cut,
		"panel location", panel.GetFocusedItem().Location)
	m.clipboard.Add(panel.GetFocusedItem().Location)
}

// Copy all selected file or directory's paths to the clipboard
func (m *model) copyMultipleItem(cut bool) {
	panel := m.getFocusedFilePanel()
	m.clipboard.Reset(cut)
	if panel.SelectedCount() == 0 {
		return
	}
	items := panel.GetSelectedLocationsSortedAsVisible()
	slog.Debug("handle_file_operations.copyMultipleItem", "cut", cut,
		"panel selected files", items)
	m.clipboard.SetItems(items)
}

func (m *model) getPasteItemCmd() tea.Cmd {
	copyItems := m.clipboard.PruneInaccessibleItemsAndGet()
	cut := m.clipboard.IsCut()
	if len(copyItems) == 0 {
		return nil
	}
	return m.getPasteCmdTo(m.getFocusedFilePanel().Location, copyItems, cut)
}

// getTransferToPanelCmd copies or moves the selected items (or the item under
// the cursor in browser mode) of the focused panel to the panel at targetIndex,
// bypassing the clipboard.
func (m *model) getTransferToPanelCmd(targetIndex int, cut bool) tea.Cmd {
	items, targetLocation := m.getTransferItemsAndTarget(targetIndex)
	if len(items) == 0 {
		return nil
	}
	return m.getPasteCmdTo(targetLocation, items, cut)
}

// getTransferItemsAndTarget returns the items to transfer and the destination.
// Items are empty if there is nothing to do.
func (m *model) getTransferItemsAndTarget(targetIndex int) ([]string, string) {
	if targetIndex >= m.fileModel.PanelCount() || targetIndex == m.fileModel.FocusedPanelIndex {
		return nil, ""
	}
	panel := m.getFocusedFilePanel()
	var items []string
	switch {
	case panel.PanelMode == filepanel.SelectMode:
		items = panel.GetSelectedLocationsSortedAsVisible()
	case !panel.Empty():
		items = []string{panel.GetFocusedItem().Location}
	}
	if len(items) == 0 {
		return nil, ""
	}
	targetLocation := m.fileModel.FilePanels[targetIndex].Location
	if filepath.Clean(targetLocation) == filepath.Clean(panel.Location) {
		return nil, ""
	}
	return items, targetLocation
}

// pendingTransfer is a copy or move to another panel that awaits confirmation
type pendingTransfer struct {
	targetIndex int
	cut         bool
}

// askTransferToNextPanel asks for confirmation to copy or move items to the
// first panel. From the first panel it works only if there are exactly two panels.
func (m *model) askTransferToNextPanel(cut bool) {
	count := m.fileModel.PanelCount()
	if count < 2 { //nolint:mnd // a single panel has no other panel
		return
	}
	if m.fileModel.FocusedPanelIndex != 0 {
		m.askTransferToPanel(0, cut)
		return
	}
	if count > 2 { //nolint:mnd // the target is ambiguous
		m.showNotify("Ambiguous target", "There are more than two panels, use Shift+N (panel number) instead",
			notify.NoAction)
		return
	}
	m.askTransferToPanel(1, cut)
}

// askTransferToPanel asks for confirmation to copy or move items to the panel at targetIndex
func (m *model) askTransferToPanel(targetIndex int, cut bool) {
	items, target := m.getTransferItemsAndTarget(targetIndex)
	if len(items) == 0 {
		return
	}
	m.pendingTransfer = &pendingTransfer{targetIndex: targetIndex, cut: cut}
	verb := "Copy"
	if cut {
		verb = "Move"
	}
	m.showNotify(fmt.Sprintf("%s %d items?", verb, len(items)), "To: "+target, notify.TransferAction)
}

// askTransferChoice asks whether to move (Enter) or copy (c) the items to the panel at targetIndex
func (m *model) askTransferChoice(targetIndex int) {
	items, target := m.getTransferItemsAndTarget(targetIndex)
	if len(items) == 0 {
		return
	}
	m.pendingTransfer = &pendingTransfer{targetIndex: targetIndex, cut: true}
	m.showNotify(fmt.Sprintf("Move or copy %d items?", len(items)), "To: "+target, notify.TransferChoiceAction)
}

// transferChoiceKey handles the keys of the move or copy dialog
func (m *model) transferChoiceKey(msg string) tea.Cmd {
	switch {
	case msg == transferMoveKey:
		m.notifyModel.Close()
		return m.confirmTransfer()
	case msg == transferCopyKey:
		m.notifyModel.Close()
		if m.pendingTransfer != nil {
			m.pendingTransfer.cut = false
		}
		return m.confirmTransfer()
	case isCancelKey(msg):
		m.notifyModel.Close()
		m.pendingTransfer = nil
	}
	return nil
}

const (
	transferMoveKey = "m"
	transferCopyKey = "c"
)

func (m *model) confirmTransfer() tea.Cmd {
	t := m.pendingTransfer
	m.pendingTransfer = nil
	if t == nil {
		return nil
	}
	return m.getTransferToPanelCmd(t.targetIndex, t.cut)
}

func (m *model) getPasteCmdTo(panelLocation string, copyItems []string, cut bool) tea.Cmd {
	reqID := m.nextIoReqCnt()

	slog.Debug("Submitting pasteItems request", "id", reqID, "items cnt", len(copyItems), "dest", panelLocation)
	return func() tea.Msg {
		err := validatePasteOperation(panelLocation, copyItems, cut)
		if err != nil {
			return NewNotifyModalMsg(notify.New(true, "Invalid paste location", err.Error(), notify.NoAction),
				reqID)
		}
		conflicts := findPasteConflicts(panelLocation, copyItems)
		if len(conflicts) > 0 {
			return pasteConflictMsg{
				BaseMessage: BaseMessage{reqID: reqID},
				pending: &pendingPaste{
					location:  panelLocation,
					items:     copyItems,
					cut:       cut,
					conflicts: conflicts,
					overwrite: map[string]bool{},
					dests:     map[string]string{},
					reqID:     reqID,
				},
			}
		}
		return m.executePasteOperation(&m.processBarModel, panelLocation, copyItems, cut, reqID, nil)
	}
}

func validatePasteOperation(panelLocation string, copyItems []string, cut bool) error {
	// Check if trying to paste into source or subdirectory for both cut and copy operations
	for _, srcPath := range copyItems {
		// Check if trying to cut and paste into the same directory - this would be a no-op
		// and could potentially cause issues, so we prevent it
		if filepath.Dir(srcPath) == panelLocation && cut {
			return fmt.Errorf("cannot paste into parent directory of source, srcPath : %v, panelLocation : %v",
				srcPath, panelLocation)
		}
		if cut && srcPath == panelLocation {
			return errors.New("cannot paste a directory into itself")
		}

		if isAncestor(srcPath, panelLocation) {
			return fmt.Errorf("cannot %s and paste a directory into itself or its subdirectory",
				getCopyOrCutOperationName(cut))
		}
	}

	return nil
}

func pasteSingleItem(filePath string, panelLocation string, cut bool,
	process *processbar.Process, processBarModel *processbar.Model, opts *pasteOptions,
) (string, error) {
	panelLocation = opts.destDir(filePath, panelLocation)
	if opts.overwrites(filePath) {
		if err := removeForOverwrite(filepath.Join(panelLocation, filepath.Base(filePath))); err != nil {
			return "overwrite error", err
		}
	}
	if remote.IsPath(filePath) || remote.IsPath(panelLocation) {
		return "remote paste error", pasteRemote(filePath, panelLocation, cut, process, processBarModel)
	}
	if archive.Contains(filePath) || archive.IsLocation(panelLocation) {
		return "archive paste error", pasteWithArchive(filePath, panelLocation, cut)
	}
	if cut && !isExternalDiskPath(filePath) {
		dst, err := renameIfDuplicate(filepath.Join(panelLocation, filepath.Base(filePath)))
		if err == nil {
			err = moveElement(filePath, dst)
		}
		return "cut item error", err
	}
	// TODO : These error cases are hard to test. We have to somehow make the paste operations fail,
	// which is time consuming and manual. We should test these with automated testcases
	// UPD: use "chattr +i" for target catalog to fail past opeations
	err := pasteDir(filePath, filepath.Join(panelLocation, filepath.Base(filePath)),
		process, cut, processBarModel)
	if err != nil {
		return "paste item error", err
	}
	return "cut item error", nil
}

func makePasteProcessor(process processbar.Process,
	processBarModel *processbar.Model,
	panelLocation string, cut bool, opts *pasteOptions,
) processbar.FileListProcessor {
	processorFunction := func(items []string) (processbar.Process, []string) {
		notProcessed := make([]string, 0)
		if len(items) == 0 {
			markProcessDone(process, processBarModel)
			return process, notProcessed
		}
		for i, filePath := range items {
			if processBarModel.IsCancelRequested(process.ID) {
				markCancelled(&process)
				break
			}
			errMessage, err := pasteSingleItem(filePath, panelLocation, cut, &process, processBarModel, opts)

			process.CurrentFile = filepath.Base(filePath)
			if errors.Is(err, processbar.ErrCancelled) {
				markCancelled(&process)
				break
			}
			if err != nil {
				process.State = processbar.Failed
				slog.Error(errMessage, "error", err)
				slog.Debug("model.pasteItem - paste failure", "error", err,
					"current item", filePath, "errMessage", errMessage)
				process.ErrorMsg = formatFileError(filePath, err)
				notProcessed = items[i:]
				break
			}
			processBarModel.TrySendingUpdateProcessMsg(process)
		}
		if process.State == processbar.InOperation {
			process.Done = process.Total
			opts.removeEmptyDirs()
		}
		finishProcess(&process, processBarModel)
		return process, notProcessed
	}
	return processorFunction
}

func (m *model) executePasteOperation(processBarModel *processbar.Model,
	panelLocation string, items []string, cut bool, reqID int, opts *pasteOptions,
) tea.Msg {
	if len(items) == 0 {
		return NewPasteOperationMsg(processbar.Cancelled, reqID)
	}
	var operation processbar.OperationType
	if cut {
		operation = processbar.OpCut
	} else {
		operation = processbar.OpCopy
	}

	p, err := processBarModel.SendAddProcessMsgWithDetails(
		filepath.Base(items[0]),
		operation,
		getTotalFilesCnt(items), items, panelLocation, true)
	if err != nil {
		slog.Error("Cannot spawn a new process", "error", err)
		return NewPasteOperationMsg(processbar.Failed, reqID)
	}
	finalizer := func(state processbar.ProcessState, reqId int) tea.Msg { return NewPasteOperationMsg(state, reqId) }
	processor := makePasteProcessor(p, processBarModel, panelLocation, cut, opts)
	msg := m.runFileProcessor(processor, finalizer, items, reqID)
	return msg
}

func getTotalFilesCnt(copyItems []string) int {
	totalFiles := 0
	for _, folderPath := range copyItems {
		if remote.IsPath(folderPath) {
			count, err := remote.CountFiles(folderPath)
			if err != nil {
				slog.Error("Error in remote.CountFiles", "error", err)
				count = 1
			}
			totalFiles += count
			continue
		}
		if archive.Contains(folderPath) {
			totalFiles++
			continue
		}
		// TODO : Fix this. This is inefficient
		// In case of a cut operations for a directory with a lot of files
		// we are unnecessarily walking the whole directory recursively
		// while os will just perform a rename
		// So instead of few operations this will cause the cut paste
		// to read the whole directory recursively
		// we should avoid doing this.
		// Although this allows us a more detailed progress tracking
		// this make the copy/cut more inefficient
		// instead, we could just track progress based on total items in
		// copyItems
		// efficiency should be prioritized over more detailed feedback.
		count, err := countFiles(folderPath)
		if err != nil {
			slog.Error("Error in countFiles", "error", err)
			continue
		}
		totalFiles += count
	}
	return totalFiles
}

// Extract compressed file
// TODO : err should be returned and properly handled by the caller
func (m *model) getExtractFileCmd() tea.Cmd {
	panel := m.getFocusedFilePanel()
	if panel.Empty() {
		return nil
	}

	if m.rejectRemote("Cannot extract") {
		return nil
	}
	item := panel.GetFocusedItem().Location

	ext := strings.ToLower(filepath.Ext(item))
	if !common.IsExtensionExtractable(ext) {
		slog.Error("Error unexpected file", "extension type", ext, "item", item, "error", errors.ErrUnsupported)
		return nil
	}
	if m.askArchivePassword(item, true) {
		return nil
	}
	return m.extractArchiveCmd(item, false)
}

func checkFileReadable(filename string) error {
	file, err := os.Open(filename)
	if err != nil {
		return err
	}
	defer file.Close()
	return nil
}

// getSelectedOrFocusedPaths returns the newline-separated locations of all selected items in the panel,
// or the focused item's location if no items are selected.
func (m *model) getSelectedOrFocusedPaths(panel *filepanel.Model) string {
	if panel.SelectedCount() > 0 {
		return strings.Join(panel.GetSelectedLocationsSortedAsVisible(), "\n")
	}
	return panel.GetFocusedItem().Location
}

// chooserFileWriteAndQuit writes the given path string to variable.ChooserFile and initiates quitting the model.
func (m *model) chooserFileWriteAndQuit(path string) error {
	// Attempt to write to the file
	err := os.WriteFile(variable.ChooserFile, []byte(path), utils.ConfigFilePerm)
	if err != nil {
		return err
	}
	m.modelQuitState = quitInitiated
	return nil
}

// openFileWithEditor opens the selected or focused file with the default editor, or writes
// paths to the chooser file and exits if --chooser-file mode is enabled.
func (m *model) openFileWithEditor() tea.Cmd {
	panel := m.getFocusedFilePanel()
	// Check if panel is empty
	if panel.Empty() || m.rejectTable(panel.GetFocusedItem().Location) {
		return nil
	}

	if variable.ChooserFile != "" {
		err := m.chooserFileWriteAndQuit(m.getSelectedOrFocusedPaths(panel))
		if err == nil {
			return nil
		}
		// Continue with preview if file is not writable
		slog.Error("Error while writing to chooser file, continuing with open via file editor", "error", err)
	}

	if panel.GetFocusedItem().Directory {
		return nil
	}
	return m.withLocalCopy(panel.GetFocusedItem().Location, true, func(local string) tea.Cmd {
		return tea.ExecProcess(editorCommand(local), func(err error) tea.Msg {
			return editorFinished(local, err)
		})
	})
}

// ViewerEditMsg is sent when e is pressed in a viewer window
type ViewerEditMsg struct {
	BaseMessage

	path string
}

func NewViewerEditMsg(path string) ViewerEditMsg { return ViewerEditMsg{path: path} }

// ApplyToModel opens the viewed file with the default editor. The viewer closes its own window.
func (msg ViewerEditMsg) ApplyToModel(m *model) tea.Cmd {
	if variable.ChooserFile != "" {
		return m.openFileWithEditor()
	}
	return tea.ExecProcess(editorCommand(msg.path), func(err error) tea.Msg {
		return editorFinished(msg.path, err)
	})
}

// ViewerActionMsg is sent when a copy or move key is pressed in a viewer window
type ViewerActionMsg struct {
	BaseMessage

	action string
}

func NewViewerActionMsg(action string) ViewerActionMsg { return ViewerActionMsg{action: action} }

// ApplyToModel asks for confirmation to copy or move the items to the requested panel
func (msg ViewerActionMsg) ApplyToModel(m *model) tea.Cmd {
	verb, num, hasNum := strings.Cut(msg.action, ":")
	cut := strings.HasPrefix(verb, "move") || verb == "do-move"
	switch {
	case !hasNum && (verb == "delete" || verb == "delete-permanent"):
		return m.getDeleteTriggerCmd(verb == "delete-permanent")
	case hasNum && (verb == "do-copy" || verb == "do-move") && len(num) == 1 && num[0] >= '0' && num[0] <= '9':
		return m.getTransferToPanelCmd((int(num[0]-'0')+9)%10, cut) //nolint:mnd // key 0 is the tenth panel
	case !hasNum && (verb == "copy-next" || verb == "move-next"):
		m.askTransferToNextPanel(cut)
	case hasNum && (verb == "copy" || verb == "move") && len(num) == 1 && num[0] >= '0' && num[0] <= '9':
		m.askTransferToPanel((int(num[0]-'0')+9)%10, cut) //nolint:mnd // key 0 is the tenth panel
	}
	return nil
}

// ViewerNavMsg is sent when up or down is pressed in a viewer window
type ViewerNavMsg struct {
	BaseMessage

	delta int
	reply chan ViewerNavReply
}

// ViewerNavReply is the address of the viewer page of the new file, or an error
type ViewerNavReply struct {
	URL string
	Err error
}

// NewViewerNavMsg returns the message and the channel that receives the address of the new page
func NewViewerNavMsg(delta int) (ViewerNavMsg, <-chan ViewerNavReply) {
	reply := make(chan ViewerNavReply, 1)
	return ViewerNavMsg{delta: delta, reply: reply}, reply
}

// ApplyToModel moves the cursor by |delta| files in the given direction, skipping directories, and stops
// at the first or the last file. It prepares the viewer page of the file under the cursor.
func (msg ViewerNavMsg) ApplyToModel(m *model) tea.Cmd {
	panel := m.getFocusedFilePanel()
	step := 1
	if msg.delta < 0 {
		step = -1
	}
	target, files := -1, 0
	for i := panel.GetCursor() + step; i >= 0 && i < panel.ElemCount() && files < max(msg.delta, -msg.delta); i += step {
		if !panel.GetElementAtIdx(i).Directory {
			target = i
			files++
		}
	}
	if target < 0 {
		msg.reply <- ViewerNavReply{}
		return nil
	}
	for panel.GetCursor() != target {
		if step < 0 {
			panel.ListUp()
		} else {
			panel.ListDown()
		}
	}
	path := panel.GetFocusedItem().Location
	return func() tea.Msg {
		url, err := viewTarget(path)
		msg.reply <- ViewerNavReply{URL: url, Err: err}
		return nil
	}
}

// ViewerImagesMsg is sent when a viewer window asks for the images of the directory of the focused panel
type ViewerImagesMsg struct {
	BaseMessage

	reply chan []viewer.ImageItem
}

// NewViewerImagesMsg returns the message and the channel that receives the images
func NewViewerImagesMsg() (ViewerImagesMsg, <-chan []viewer.ImageItem) {
	reply := make(chan []viewer.ImageItem, 1)
	return ViewerImagesMsg{reply: reply}, reply
}

// ApplyToModel lists the local images of the focused panel, the one under the cursor is marked
func (msg ViewerImagesMsg) ApplyToModel(m *model) tea.Cmd {
	panel := m.getFocusedFilePanel()
	var items []viewer.ImageItem
	for i := range panel.ElemCount() {
		el := panel.GetElementAtIdx(i)
		if el.Directory || (remote.IsPath(el.Location) && !remote.IsWebDAVPath(el.Location)) ||
			!viewer.IsImage(el.Location) {
			continue
		}
		items = append(items, viewer.ImageItem{Path: el.Location, Current: i == panel.GetCursor(),
			Selected: panel.CheckSelected(el.Location)})
	}
	msg.reply <- items
	return nil
}

// ViewerGotoMsg is sent when an image is chosen in the image column of a viewer window
type ViewerGotoMsg struct {
	BaseMessage

	path  string
	reply chan ViewerNavReply
}

// NewViewerGotoMsg returns the message and the channel that receives the address of the new page
func NewViewerGotoMsg(path string) (ViewerGotoMsg, <-chan ViewerNavReply) {
	reply := make(chan ViewerNavReply, 1)
	return ViewerGotoMsg{path: path, reply: reply}, reply
}

// ApplyToModel moves the cursor to the file and prepares its viewer page
func (msg ViewerGotoMsg) ApplyToModel(m *model) tea.Cmd {
	panel := m.getFocusedFilePanel()
	for i := range panel.ElemCount() {
		if panel.GetElementAtIdx(i).Location != msg.path {
			continue
		}
		for panel.GetCursor() != i {
			if panel.GetCursor() > i {
				panel.ListUp()
			} else {
				panel.ListDown()
			}
		}
		return func() tea.Msg {
			url, err := viewTarget(msg.path)
			msg.reply <- ViewerNavReply{URL: url, Err: err}
			return nil
		}
	}
	msg.reply <- ViewerNavReply{}
	return nil
}

// ViewerSelectMsg is sent when a viewer window toggles or asks for the selection of the focused item
type ViewerSelectMsg struct {
	BaseMessage

	toggle bool
	reply  chan bool
}

// NewViewerSelectMsg returns the message and the channel that receives whether the item is selected
func NewViewerSelectMsg(toggle bool) (ViewerSelectMsg, <-chan bool) {
	reply := make(chan bool, 1)
	return ViewerSelectMsg{toggle: toggle, reply: reply}, reply
}

// ApplyToModel toggles the selection of the focused item if requested, and reports it
func (msg ViewerSelectMsg) ApplyToModel(m *model) tea.Cmd {
	panel := m.getFocusedFilePanel()
	if msg.toggle {
		panel.ToggleSelectFocusedItem()
	}
	msg.reply <- !panel.EmptyOrInvalid() && panel.CheckSelected(panel.GetFocusedItem().Location)
	return nil
}

// viewTarget registers path with the viewer and returns the address of its page
func viewTarget(path string) (string, error) {
	var choices []viewer.Choice
	for _, e := range editors.Resolve(path, false) {
		if !e.Terminal {
			choices = append(choices, viewer.Choice{Name: e.Name, Launch: e.Launch})
		}
	}
	if remote.IsPath(path) {
		local, err := fetchRemoteForView(path)
		if err != nil {
			return "", err
		}
		path = local
	}
	return viewer.URL(path, choices)
}

// openWithEditor opens the focused item with an external editor, asking which
// one to use if there are several
func (m *model) openWithEditor() tea.Cmd {
	panel := m.getFocusedFilePanel()
	if panel.Empty() {
		return nil
	}
	item := panel.GetFocusedItem()
	if m.rejectTable(item.Location) {
		return nil
	}
	list := editors.Resolve(item.Location, item.Directory)
	if len(list) == 1 {
		return m.runEditor(list[0], item.Location)
	}
	names := make([]string, len(list))
	for i, e := range list {
		names[i] = e.Name
	}
	m.pendingEditors = list
	m.pendingEditPath = item.Location
	m.pickerPurpose = pickEditor
	m.editorPicker.Open("Open with", names)
	return nil
}

// rejectTable tells the user that a table of an SQLite database cannot be edited or opened with an editor
func (m *model) rejectTable(path string) bool {
	if _, _, ok := archive.SQLiteTable(path); !ok {
		return false
	}
	m.showNotify("Not available", "Tables of SQLite databases cannot be edited. Use the viewer (v).", notify.NoAction)
	return true
}

// noProperty is the picker item that removes the property column
const noProperty = "(none)"

// maxPropertyKey is the highest digit that selects a property in the picker
const maxPropertyKey = 9

// openPropertyPicker asks which property of the items to show in a column of the focused file panel
func (m *model) openPropertyPicker() {
	items := append([]string{noProperty}, metadata.Properties()...)
	m.pickerPurpose = pickProperty
	m.editorPicker.Open("Show Property", items)
	labels := make([]string, len(items))
	labels[0] = "-"
	for i := 1; i < len(items) && i <= maxPropertyKey+1; i++ {
		labels[i] = strconv.Itoa(i - 1)
	}
	m.editorPicker.SetColumns(labels, nil)
	if i := slices.Index(items, m.getFocusedFilePanel().Property); i > 0 {
		m.editorPicker.Cursor = i
	}
}

func (m *model) confirmEditorPicker() tea.Cmd {
	if m.pickerPurpose == pickStage {
		return m.confirmGitStaging()
	}
	idx := m.editorPicker.Cursor
	m.editorPicker.Close()
	purpose := m.pickerPurpose
	m.pickerPurpose = pickEditor
	if purpose == pickProduct {
		return m.generateProduct(idx)
	}
	if purpose == pickLog {
		return m.confirmGitLog(idx)
	}
	if purpose == pickBranch {
		return m.confirmGitBranch(idx)
	}
	if purpose == pickExif {
		return nil
	}
	if purpose == pickTrash {
		return m.restoreFromTrash(idx)
	}
	if purpose == pickContainer {
		return m.openContainer(idx)
	}
	if purpose == pickProperty {
		property := ""
		if idx > 0 && idx < len(m.editorPicker.Items) {
			property = m.editorPicker.Items[idx]
		}
		m.getFocusedFilePanel().SetProperty(property)
		return nil
	}
	if idx >= len(m.pendingEditors) {
		return nil
	}
	return m.runEditor(m.pendingEditors[idx], m.pendingEditPath)
}

// materialize makes a file inside an archive or on a remote host available as a local file
func materialize(path string) (string, error) {
	if remote.IsPath(path) {
		return remote.Materialize(path)
	}
	return archive.Materialize(path)
}

// editorFinished uploads the edited copy of a remote file back to its host
func editorFinished(local string, err error) tea.Msg {
	if _, pushErr := remote.PushIfChanged(local); pushErr != nil {
		slog.Error("Error while uploading the edited remote file", "error", pushErr)
		if err == nil {
			err = pushErr
		}
	}
	return editorFinishedMsg{err}
}

func (m *model) runEditor(e editors.Editor, path string) tea.Cmd {
	return m.withLocalCopy(path, true, func(local string) tea.Cmd {
		return m.runEditorLocal(e, local)
	})
}

func (m *model) runEditorLocal(e editors.Editor, path string) tea.Cmd {
	if e.Terminal {
		return tea.ExecProcess(editorCommand(path), func(err error) tea.Msg {
			return editorFinished(path, err)
		})
	}
	reqID := m.nextIoReqCnt()
	return func() tea.Msg {
		if err := e.Launch(path); err != nil {
			slog.Error("Error while launching editor", "editor", e.Name, "error", err)
			return NewNotifyModalMsg(notify.New(true, "Cannot launch "+e.Name, err.Error(), notify.NoAction), reqID)
		}
		return nil
	}
}

// viewFile opens the focused file in the browser-based viewer
func (m *model) viewFile() tea.Cmd {
	panel := m.getFocusedFilePanel()
	if panel.Empty() {
		return nil
	}
	path := panel.GetFocusedItem().Location
	reqID := m.nextIoReqCnt()
	var choices []viewer.Choice
	for _, e := range editors.Resolve(path, false) {
		if !e.Terminal {
			choices = append(choices, viewer.Choice{Name: e.Name, Launch: e.Launch})
		}
	}
	return func() tea.Msg {
		if remote.IsPath(path) {
			local, err := fetchRemoteForView(path)
			if err != nil {
				return NewNotifyModalMsg(notify.New(true, "Cannot view file", err.Error(), notify.NoAction), reqID)
			}
			path = local
		}
		if err := viewer.Open(path, choices); err != nil {
			slog.Error("Error while opening viewer", "error", err)
			return NewNotifyModalMsg(notify.New(true, "Cannot view file", err.Error(), notify.NoAction), reqID)
		}
		return nil
	}
}

// serveHTML opens the HTML file under the cursor in the browser, through a local web server.
// It does nothing for other files.
func (m *model) serveHTML() tea.Cmd {
	panel := m.getFocusedFilePanel()
	if panel.Empty() {
		return nil
	}
	path := panel.GetFocusedItem().Location
	if ext := strings.ToLower(filepath.Ext(path)); ext != ".html" && ext != ".htm" {
		return nil
	}
	reqID := m.nextIoReqCnt()
	return func() tea.Msg {
		if remote.IsPath(path) {
			local, err := fetchRemoteForView(path)
			if err != nil {
				return NewNotifyModalMsg(notify.New(true, "Cannot open file", err.Error(), notify.NoAction), reqID)
			}
			path = local
		}
		if err := viewer.OpenSite(path); err != nil {
			slog.Error("Error while serving HTML file", "error", err)
			return NewNotifyModalMsg(notify.New(true, "Cannot open file", err.Error(), notify.NoAction), reqID)
		}
		return nil
	}
}

// openKeyboardMap shows the hotkeys on a picture of a keyboard in the browser-based viewer
func openKeyboardMap() tea.Cmd {
	body := keyboardmap.Render(helpmenu.Bindings()) + helpmenu.Table()
	return func() tea.Msg {
		if err := viewer.OpenPage("Keyboard layout", body); err != nil {
			slog.Error("Error while opening the keyboard layout", "error", err)
			return NewNotifyModalMsg(notify.New(true, "Cannot open keyboard layout", err.Error(), notify.NoAction), 0)
		}
		return nil
	}
}

// maxRemoteViewSize is the biggest remote file that is downloaded just to be viewed
const maxRemoteViewSize = 5 << 20

// fetchRemoteForView downloads a small remote file. It blocks, so run it in a cmd.
func fetchRemoteForView(path string) (string, error) {
	info, err := remote.Stat(path)
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		return "", errors.New("this is a directory")
	}
	if info.Size() > maxRemoteViewSize {
		return "", fmt.Errorf("remote files bigger than %s cannot be viewed, open it with the editor instead",
			common.FormatFileSize(maxRemoteViewSize))
	}
	return remote.Materialize(path)
}

// editorCommand builds a command that opens path with the configured editor
func editorCommand(path string) *exec.Cmd {
	editor := common.Config.Editor
	if editor == "" {
		editor = os.Getenv("EDITOR")
	}

	// Make sure there is an editor
	if editor == "" {
		if runtime.GOOS == utils.OsWindows {
			editor = "notepad"
		} else {
			editor = "nano"
		}
	}

	// Split the editor command into command and arguments
	parts := strings.Fields(editor)
	cmd := parts[0]

	//nolint:gocritic // appendAssign: intentionally creating a new slice
	args := append(parts[1:], path)

	return exec.Command(cmd, args...) //nolint:gosec // Editor command is intentionally user-configurable.
}

// Open directory with default editor
func (m *model) openDirectoryWithEditor() tea.Cmd {
	if variable.ChooserFile != "" {
		err := m.chooserFileWriteAndQuit(m.getFocusedFilePanel().Location)
		if err == nil {
			return nil
		}
		// Continue with preview if file is not writable
		slog.Error("Error while writing to chooser file, continuing with open via directory editor", "error", err)
	}

	editor := common.Config.DirEditor

	if editor == "" {
		switch runtime.GOOS {
		case utils.OsWindows:
			editor = "explorer"
		case utils.OsDarwin:
			editor = "open"
		default:
			editor = "vi"
		}
	}

	// Split the editor command into command and arguments
	parts := strings.Fields(editor)
	cmd := parts[0]
	//nolint:gocritic // appendAssign: intentionally creating a new slice
	args := append(parts[1:], m.getFocusedFilePanel().Location)

	c := exec.Command(cmd, args...)
	return tea.ExecProcess(c, func(err error) tea.Msg {
		return editorFinishedMsg{err}
	})
}

// Copy file path
// TODO: This is also an IO operations, do it via tea.Cmd
func (m *model) copyPath() {
	panel := m.getFocusedFilePanel()
	title := "Copy the current directory path?"
	if count := panel.SelectedCount(); count > 0 {
		title = fmt.Sprintf("Copy %d paths?", count)
	}
	inRepo := m.pathsInGitRepo(m.pathsToCopy(panel))
	inArchive := slices.ContainsFunc(m.pathsToCopy(panel), func(p string) bool {
		_, _, ok := archive.Split(p)
		return ok
	})
	content := "Absolute, name, or full name"
	if inArchive {
		content = "Absolute, name, full name, or relative to the archive"
	}
	if inRepo {
		content = "Absolute, name, full name, or git-relative"
	}
	m.showNotify(title, content, notify.CopyPathAction)
	if !inRepo {
		m.notifyModel.SetNoGit()
	}
	if inArchive {
		m.notifyModel.SetInArchive()
	}
}

func (m *model) writeClipboard(text string) error {
	if m.clipboardWriter != nil {
		return m.clipboardWriter(text)
	}

	return clipboard.WriteAll(text)
}
