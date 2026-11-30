package internal

import (
	"context"
	"errors"
	"log/slog"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/shirou/gopsutil/v4/disk"

	tea "charm.land/bubbletea/v2"

	variable "github.com/yorukot/superfile/src/config"
	"github.com/yorukot/superfile/src/internal/ui/notify"
	"github.com/yorukot/superfile/src/pkg/utils"
)

const unmountTimeout = 60 * time.Second

// askUnmountSelected asks for the confirmation to unmount the disk under the sidebar cursor
func (m *model) askUnmountSelected() {
	mountPoint := m.sidebarModel.SelectedDiskLocation()
	if mountPoint == "" {
		return
	}
	if runtime.GOOS == utils.OsWindows {
		m.showNotify("Cannot unmount", "Unmounting is not supported on this system", notify.NoAction)
		return
	}
	m.pendingUnmount = mountPoint
	m.notifyModel = notify.New(true, "Unmount disk", "Unmount "+mountPoint+"?", notify.UnmountAction)
}

func (m *model) confirmUnmount() tea.Cmd {
	mountPoint := m.pendingUnmount
	m.pendingUnmount = ""
	if mountPoint == "" {
		return nil
	}
	// Panels inside the disk would keep it busy
	m.leaveMountPoint(mountPoint)
	reqID := m.nextIoReqCnt()
	return func() tea.Msg {
		return unmountResultMsg{
			BaseMessage: BaseMessage{reqID: reqID},
			mountPoint:  mountPoint,
			err:         unmountDisk(mountPoint),
		}
	}
}

// unmountResultMsg carries the result of unmounting a disk
type unmountResultMsg struct {
	BaseMessage

	mountPoint string
	err        error
}

func (msg unmountResultMsg) ApplyToModel(m *model) tea.Cmd {
	if msg.err != nil {
		m.showNotify("Cannot unmount "+msg.mountPoint, msg.err.Error(), notify.NoAction)
		return nil
	}
	m.sidebarModel.UpdateDirectories()
	m.showNotify("Unmounted", msg.mountPoint+" can be removed now", notify.NoAction)
	return nil
}

// leaveMountPoint moves the panels that are inside the unmounted disk to the home directory
func (m *model) leaveMountPoint(mountPoint string) {
	prefix := strings.TrimSuffix(mountPoint, "/") + "/"
	for i := range m.fileModel.FilePanels {
		panel := &m.fileModel.FilePanels[i]
		if panel.Location != mountPoint && !strings.HasPrefix(panel.Location, prefix) {
			continue
		}
		if err := panel.UpdateCurrentFilePanelDir(variable.HomeDir); err != nil {
			slog.Error("Error leaving unmounted disk", "error", err)
		}
	}
}

// unmountDisk unmounts the filesystem mounted at mountPoint
func unmountDisk(mountPoint string) error {
	var args []string
	switch runtime.GOOS {
	case utils.OsDarwin:
		args = []string{"diskutil", "unmount", mountPoint}
	default:
		args = []string{"umount", mountPoint}
		// udisks does not need root privileges
		if _, err := exec.LookPath("udisksctl"); err == nil {
			if dev := deviceOf(mountPoint); dev != "" {
				args = []string{"udisksctl", "unmount", "-b", dev}
			}
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), unmountTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, args[0], args[1:]...).CombinedOutput() //nolint:gosec // fixed commands
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return errors.New(msg)
	}
	return nil
}

// deviceOf returns the block device mounted at mountPoint
func deviceOf(mountPoint string) string {
	parts, err := disk.Partitions(false)
	if err != nil {
		return ""
	}
	for _, p := range parts {
		if p.Mountpoint == mountPoint {
			return p.Device
		}
	}
	return ""
}
