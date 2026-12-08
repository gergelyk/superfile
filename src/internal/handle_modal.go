package internal

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/yorukot/superfile/src/internal/archive"
	"github.com/yorukot/superfile/src/internal/remote"
	"github.com/yorukot/superfile/src/internal/ui/filepanel"
	"github.com/yorukot/superfile/src/internal/ui/notify"
	"github.com/yorukot/superfile/src/internal/ui/processbar"
	"github.com/yorukot/superfile/src/pkg/utils"
)

// Cancel typing modal e.g. create file or directory
func (m *model) cancelTypingModal() {
	m.typingModal.textInput.Blur()
	m.typingModal.open = false
	m.typingModal.md5Sources = nil
	m.typingModal.git = nil
	m.typingModal.filter = false
	m.typingModal.pinLocation = ""
	m.typingModal.nameSelected = false
	m.typingModal.err = ""
}

// Confirm to create file or directory. Returns the path of the created item
func createItem(location, item string) (string, error) {
	if err := checkFileNameValidity(item); err != nil {
		slog.Error("Errow while createItem during item creation", "error", err)
		return "", err
	}
	path := filepath.Join(location, item)
	if remote.IsPath(location) {
		if !strings.HasSuffix(item, string(filepath.Separator)) {
			path, _ = renameIfDuplicate(path)
			return path, remote.CreateFile(path)
		}
		return path, remote.MkdirAll(path)
	}
	if archive.IsLocation(location) {
		if !strings.HasSuffix(item, string(filepath.Separator)) {
			return "", errors.New("only directories can be created inside an archive")
		}
		return path, archive.Mkdir(path)
	}
	if !strings.HasSuffix(item, string(filepath.Separator)) {
		path, _ = renameIfDuplicate(path)
		if err := os.MkdirAll(filepath.Dir(path), utils.UserDirPerm); err != nil {
			slog.Error("Error while createItem during directory creation", "error", err)
			return "", err
		}
		f, err := os.Create(path)
		if err != nil {
			slog.Error("Error while createItem during file creation", "error", err)
			return "", err
		}
		defer f.Close()
	} else {
		err := os.MkdirAll(path, utils.UserDirPerm)
		if err != nil {
			slog.Error("Error while createItem during directory creation", "error", err)
			return "", err
		}
	}
	return path, nil
}

func (m *model) getCreateCmd() tea.Cmd {
	if !m.typingModal.open {
		return nil
	}

	items := []string{m.typingModal.textInput.Value()}
	location := m.typingModal.location

	reqID := m.nextIoReqCnt()
	slog.Debug("Submitting create request", "id", reqID, "items cnt", len(items))
	m.cancelTypingModal()
	return func() tea.Msg {
		return m.createOperation(&m.processBarModel, location, items, reqID)
	}
}

func (m *model) createOperation(
	processBarModel *processbar.Model,
	location string,
	items []string,
	reqID int,
) tea.Msg {
	if len(items) == 0 {
		return NewCreateOperationMsg(processbar.Cancelled, reqID, "")
	}
	p, err := processBarModel.SendAddProcessMsgWithDetails(filepath.Base(items[0]), processbar.OpCreate,
		len(items), items, location, true)
	if err != nil {
		slog.Error("Cannot spawn a new process", "error", err)
		return NewCreateOperationMsg(processbar.Failed, reqID, "")
	}
	// the first created item gets the cursor
	var created string
	finalizer := func(state processbar.ProcessState, reqID int) tea.Msg {
		return NewCreateOperationMsg(state, reqID, topLevelUnder(location, created))
	}
	processor := makeCreateProcessor(location, &created, p, processBarModel)
	msg := m.runFileProcessor(processor, finalizer, items, reqID)
	return msg
}

func makeCreateProcessor(location string,
	firstCreated *string,
	process processbar.Process,
	processBarModel *processbar.Model) processbar.FileListProcessor {
	processorFunction := func(items []string) (processbar.Process, []string) {
		notProcessed := make([]string, 0)
		if len(items) == 0 {
			markProcessDone(process, processBarModel)
			return process, notProcessed
		}

		for i, item := range items {
			created, err := createItem(location, item)
			if err != nil {
				process.State = processbar.Failed
				slog.Error("Error in create operation", "item", item, "error", err)
				process.ErrorMsg = formatFileError(item, err)
				notProcessed = items[i:]
				break
			}
			if *firstCreated == "" {
				*firstCreated = created
			}
			process.CurrentFile = filepath.Base(item)
			process.Done++
			processBarModel.TrySendingUpdateProcessMsg(process)
		}

		if process.State != processbar.Failed {
			process.State = processbar.Successful
			markProcessDone(process, processBarModel)
		}
		return process, notProcessed
	}
	return processorFunction
}

// Cancel rename file or directory
func (m *model) cancelRename() {
	panel := m.getFocusedFilePanel()
	panel.Rename.Blur()
	panel.Renaming = false
	panel.RenameSelected = false
	m.fileModel.Renaming = false
}

// Connfirm rename file or directory
func (m *model) confirmRename() tea.Cmd {
	panel := m.getFocusedFilePanel()

	// Although we dont expect this to happen based on our current flow
	// Just adding it here to be safe
	if panel.Empty() {
		slog.Error("confirmRename called on empty panel")
		return nil
	}

	oldPath := panel.GetFocusedItem().Location
	newPath := filepath.Join(panel.Location, panel.Rename.Value())

	var cmd tea.Cmd
	if remote.IsPath(oldPath) {
		// The network must not block the UI
		reqID := m.nextIoReqCnt()
		cmd = func() tea.Msg {
			if err := remote.Rename(oldPath, newPath); err != nil {
				slog.Error("Error while confirmRename during remote rename", "error", err)
				return NewNotifyModalMsg(notify.New(true, "Cannot rename", err.Error(), notify.NoAction), reqID)
			}
			return RemoteChangedMsg{BaseMessage: BaseMessage{reqID: reqID}, renamed: newPath}
		}
	} else {
		rename := os.Rename
		if archive.Contains(oldPath) {
			rename = archive.Rename
		}
		err := rename(oldPath, newPath)
		if err != nil {
			slog.Error("Error while confirmRename during rename", "error", err)
			if archive.Contains(oldPath) {
				m.showNotify("Cannot rename", err.Error(), notify.NoAction)
			}
			// Dont return. We have to also reset the panel and model information
		} else {
			panel.TargetFile = filepath.Base(newPath)
			panel.UpdateElementsIfNeeded(true, m.fileModel.DisplayDotFiles)
		}
	}
	m.fileModel.Renaming = false
	panel.Rename.Blur()
	panel.Renaming = false
	panel.RenameSelected = false
	return cmd
}

func (m *model) confirmSortOptions() {
	panel := m.getFocusedFilePanel()
	panel.SortKind = m.sortModal.GetSelectedKind()
	if property, ok := filepanel.SizeProperty(panel.SortKind); ok {
		panel.SetProperty(property)
	}
	m.sortModal.Close()
}

// Cancel search, this will clear all searchbar input
func (m *model) cancelSearch() {
	panel := m.getFocusedFilePanel()
	panel.SearchBar.Blur()
	panel.SearchBar.SetValue("")
}

// Confirm search. This will exit the search bar and filter the files
func (m *model) confirmSearch() {
	panel := m.getFocusedFilePanel()
	panel.SearchBar.Blur()
}

func (m *model) getFocusedFilePanel() *filepanel.Model {
	return m.fileModel.GetFocusedFilePanel()
}

// topLevelUnder returns the item of location that contains path, or path itself if it is directly in location.
// It is empty if there is no path.
func topLevelUnder(location, path string) string {
	if path == "" {
		return ""
	}
	rel, err := filepath.Rel(location, path)
	if err != nil {
		return path
	}
	first, _, _ := strings.Cut(rel, string(filepath.Separator))
	return filepath.Join(location, first)
}
