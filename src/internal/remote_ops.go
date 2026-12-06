package internal

import (
	"errors"
	"log/slog"
	"path/filepath"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/yorukot/superfile/src/internal/remote"
	"github.com/yorukot/superfile/src/internal/ui/notify"
	"github.com/yorukot/superfile/src/internal/ui/processbar"
	"github.com/yorukot/superfile/src/internal/ui/remotemodal"
)

// pasteRemote copies or moves between local and remote locations, in any combination
func pasteRemote(src, dstDir string, cut bool, process *processbar.Process,
	processBarModel *processbar.Model,
) error {
	dst, err := renameIfDuplicate(filepath.Join(dstDir, filepath.Base(src)))
	if err != nil {
		return err
	}
	onFile := func(name string) {
		process.CurrentFile = name
		process.Done++
		processBarModel.TrySendingUpdateProcessMsg(*process)
	}
	cancelled := func() bool { return processBarModel.IsCancelRequested(process.ID) }
	if cut {
		err = remote.Move(src, dst, onFile, cancelled)
	} else {
		err = remote.Copy(src, dst, onFile, cancelled)
	}
	if errors.Is(err, remote.ErrCancelled) {
		return processbar.ErrCancelled
	}
	return err
}

// rejectRemote shows a notification and returns true if the focused panel is remote
func (m *model) rejectRemote(title string) bool {
	if remote.IsPath(m.getFocusedFilePanel().Location) {
		m.showNotify(title, "This operation is not supported on remote locations", notify.NoAction)
		return true
	}
	return false
}

// openRemoteModal shows the connection dialog
func (m *model) openRemoteModal(host remote.Host, target, bookmark string) tea.Cmd {
	m.pendingBookmark, m.pendingBookmarkHost = bookmark, host
	m.pendingBookmarkLoc = ""
	if bookmark != "" {
		m.pendingBookmarkLoc = target
	}
	m.remoteModal.Open(host, target)
	return textinput.Blink
}

// handleRemoteSave saves the settings of the connection dialog into the bookmark it was opened from
func (m *model) handleRemoteSave(msg remotemodal.SaveMsg) {
	if !m.remoteModal.IsOpen() {
		return
	}
	if err := m.sidebarModel.ReplacePinned(m.pendingBookmarkLoc, m.pendingBookmark, msg.Path); err != nil {
		m.remoteModal.SetError(err.Error())
		return
	}
	m.remoteModal.Close()
	name := m.pendingBookmark
	if m.pendingBookmarkLoc == "" || name == "" {
		name = remote.Label(msg.Path)
	}
	m.pendingBookmark, m.pendingBookmarkLoc = "", ""
	m.sidebarModel.UpdateDirectories()
	m.sidebarModel.SelectBookmark(msg.Path, name)
	if m.focusPanel != sidebarFocus {
		m.focusOnSideBar()
	}
}

// handleRemoteResult opens the remote location in a new panel once connected
func (m *model) handleRemoteResult(msg remotemodal.ResultMsg) tea.Cmd {
	if !m.remoteModal.HandleResult(msg) {
		return nil
	}
	host := m.remoteModal.Host()
	target := msg.Path
	remote.ClearCache()
	cmd, err := m.createNewFilePanel(target)
	if err != nil {
		// No room for another panel
		if navErr := m.updateCurrentFilePanelDir(target); navErr != nil {
			m.showNotify("Cannot open "+host.String(), navErr.Error(), notify.NoAction)
		}
	}
	// The dialog allows changing the server, user and port, then it is not the bookmark any more
	if m.pendingBookmark != "" && m.pendingBookmarkHost == host {
		panel := m.getFocusedFilePanel()
		panel.BookmarkName, panel.BookmarkLocation = m.pendingBookmark, target
	}
	m.pendingBookmark = ""
	return cmd
}

// localCopyMsg carries a downloaded copy of a remote file
type localCopyMsg struct {
	BaseMessage

	local string
	err   error
	next  func(local string) tea.Cmd
}

func (msg localCopyMsg) ApplyToModel(m *model) tea.Cmd {
	if msg.err != nil {
		slog.Error("Error while downloading the remote file", "error", msg.err)
		m.showNotify("Cannot download file", msg.err.Error(), notify.NoAction)
		return nil
	}
	return msg.next(msg.local)
}

// withLocalCopy calls next with a local copy of a file from an archive or a remote host.
// Remote files are downloaded in the background, so that the UI stays responsive.
// With fallback, the original path is used if an archive file cannot be extracted.
func (m *model) withLocalCopy(path string, fallback bool, next func(local string) tea.Cmd) tea.Cmd {
	if !remote.IsPath(path) {
		local, err := materialize(path)
		if err != nil {
			slog.Error("Error while extracting file from archive", "error", err)
			if !fallback {
				return nil
			}
			local = path
		}
		return next(local)
	}
	reqID := m.nextIoReqCnt()
	return func() tea.Msg {
		local, err := remote.Materialize(path)
		return localCopyMsg{BaseMessage: BaseMessage{reqID: reqID}, local: local, err: err, next: next}
	}
}
