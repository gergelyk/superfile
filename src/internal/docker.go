package internal

import (
	tea "charm.land/bubbletea/v2"

	"github.com/yorukot/superfile/src/internal/common"
	"github.com/yorukot/superfile/src/internal/remote"
	"github.com/yorukot/superfile/src/internal/ui/notify"
)

// openDockerPicker lists the running containers
func (m *model) openDockerPicker() {
	containers, err := remote.RunningContainers()
	if err != nil {
		m.showNotify("Cannot list containers", err.Error(), notify.NoAction)
		return
	}
	if len(containers) == 0 {
		m.showNotify("No containers", "There are no running Docker containers", notify.NoAction)
		return
	}
	names := make([]string, len(containers))
	ids := make([]string, len(containers))
	m.pendingContainers = make([]string, len(containers))
	for i, c := range containers {
		m.pendingContainers[i] = c.Name
		names[i], ids[i] = c.Name, c.ID
	}
	m.pickerPurpose = pickContainer
	m.editorPicker.Open("Docker containers", names)
	m.editorPicker.SetColumns(pickerLetters(len(containers)), ids)
}

// pickerLetters returns n letters that select the items of the picker. Letters that have a meaning
// in the picker are skipped, so the items at the end may have no letter.
func pickerLetters(n int) []string {
	taken := map[string]bool{" ": true}
	for _, keys := range [][]string{
		common.Hotkeys.QuitKeys(), common.Hotkeys.OpenDocker, common.Hotkeys.Confirm,
		common.Hotkeys.ListUp, common.Hotkeys.ListDown, common.Hotkeys.PageUp, common.Hotkeys.PageDown,
	} {
		for _, k := range keys {
			taken[k] = true
		}
	}
	labels := make([]string, n)
	next := 0
	for c := 'a'; c <= 'z' && next < n; c++ {
		if !taken[string(c)] {
			labels[next] = string(c)
			next++
		}
	}
	return labels
}

// openContainer opens the files of the container in a new panel
func (m *model) openContainer(idx int) tea.Cmd {
	if idx < 0 || idx >= len(m.pendingContainers) {
		return nil
	}
	host := remote.ContainerHost(m.pendingContainers[idx])
	if err := remote.ConnectDocker(host); err != nil {
		m.showNotify("Cannot open "+host.Addr, err.Error(), notify.NoAction)
		return nil
	}
	remote.ClearCache()
	target := host.Path("/")
	cmd, err := m.createNewFilePanel(target)
	if err != nil {
		// No room for another panel
		if navErr := m.updateCurrentFilePanelDir(target); navErr != nil {
			m.showNotify("Cannot open "+host.Addr, navErr.Error(), notify.NoAction)
		}
	}
	return cmd
}

// openRemoteBookmark opens a bookmarked remote location in a new panel. Panels of the same server
// share its connection. When there is no room for another panel, the focused one is used.
func (m *model) openRemoteBookmark(host remote.Host, name, location string) tea.Cmd {
	if host.IsDocker() {
		if err := remote.ConnectDocker(host); err != nil {
			m.focusPanel = nonePanelFocus
			m.getFocusedFilePanel().IsFocused = true
			m.showNotify("Cannot open "+host.Addr, err.Error(), notify.NoAction)
			return nil
		}
	}
	remote.ClearCache()
	cmd, err := m.createNewFilePanel(location)
	if err != nil {
		m.focusPanel = nonePanelFocus
		if navErr := m.updateCurrentFilePanelDir(location); navErr != nil {
			m.showNotify("Cannot open "+host.Addr, navErr.Error(), notify.NoAction)
		}
		m.getFocusedFilePanel().IsFocused = true
	}
	panel := m.getFocusedFilePanel()
	panel.BookmarkName, panel.BookmarkLocation = name, location
	return cmd
}
