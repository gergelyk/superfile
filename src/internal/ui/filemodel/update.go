package filemodel

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/yorukot/superfile/src/internal/remote"
	"github.com/yorukot/superfile/src/internal/ui/filepanel"
	"github.com/yorukot/superfile/src/internal/ui/preview"
)

// Sets the directory of the panel next to the focused one (delta -1 for left,
// 1 for right), creating it if there is none. Focus stays on the current panel.
func (m *Model) OpenDirInAdjacentPanel(delta int, location string) (tea.Cmd, error) {
	target := m.FocusedPanelIndex + delta
	if target >= 0 && target < m.PanelCount() {
		if err := m.FilePanels[target].UpdateCurrentFilePanelDir(location); err != nil {
			return nil, err
		}
		m.FilePanels[target].UpdateElementsIfNeeded(true, m.DisplayDotFiles)
		return m.GetFilePreviewCmd(false), nil
	}
	if m.PanelCount() >= m.MaxFilePanel {
		return nil, ErrMaximumPanelCount
	}
	if _, err := statLocation(location); err != nil {
		return nil, fmt.Errorf("cannot access location : %s", location)
	}

	focused := m.GetFocusedFilePanel()
	newPanel := filepanel.New(location, false, "", focused.SortKind, focused.SortReversed)
	newPanel.SetHeight(m.Height)
	if delta < 0 {
		m.FilePanels = append([]filepanel.Model{newPanel}, m.FilePanels...)
		m.FocusedPanelIndex++
	} else {
		m.FilePanels = append(m.FilePanels, newPanel)
	}
	m.updateChildComponentWidth()
	return m.ensurePreviewDimensionsSync(), nil
}

func (m *Model) CreateNewFilePanel(location string) (tea.Cmd, error) {
	return m.createFilePanelAt(location, m.PanelCount())
}

// Create a new panel right after the focused one
func (m *Model) CreateNewFilePanelAfterCurrent(location string) (tea.Cmd, error) {
	return m.createFilePanelAt(location, m.FocusedPanelIndex+1)
}

func (m *Model) createFilePanelAt(location string, index int) (tea.Cmd, error) {
	if m.PanelCount() >= m.MaxFilePanel {
		return nil, ErrMaximumPanelCount
	}

	if _, err := statLocation(location); err != nil {
		return nil, fmt.Errorf("cannot access location : %s", location)
	}

	newPanel := filepanel.New(
		location, false, "", m.GetFocusedFilePanel().SortKind,
		m.GetFocusedFilePanel().SortReversed)
	m.FilePanels = slices.Insert(m.FilePanels, index, newPanel)

	newPanelIndex := index

	m.FilePanels[newPanelIndex].SetHeight(m.Height)
	m.FilePanels[m.FocusedPanelIndex].IsFocused = false
	m.FilePanels[newPanelIndex].IsFocused = true
	m.FocusedPanelIndex = newPanelIndex

	m.updateChildComponentWidth()
	return m.ensurePreviewDimensionsSync(), nil
}

func (m *Model) CloseFilePanel() (tea.Cmd, error) {
	if m.PanelCount() <= 1 {
		return nil, ErrMinimumPanelCount
	}

	if remote.IsPath(m.FilePanels[m.FocusedPanelIndex].Location) {
		remote.ClearCache()
	}
	if t := m.FilePanels[m.FocusedPanelIndex].Terminal; t != nil {
		t.Close()
	}
	m.FilePanels = append(m.FilePanels[:m.FocusedPanelIndex],
		m.FilePanels[m.FocusedPanelIndex+1:]...)

	if m.FocusedPanelIndex != 0 {
		m.FocusedPanelIndex--
	}
	m.FilePanels[m.FocusedPanelIndex].IsFocused = true
	m.updateChildComponentWidth()

	return m.ensurePreviewDimensionsSync(), nil
}

// CloseOtherPanels closes all panels except the first one and focuses it.
func (m *Model) CloseOtherPanels() tea.Cmd {
	if m.PanelCount() <= 1 {
		return nil
	}
	for _, p := range m.FilePanels[1:] {
		if t := p.Terminal; t != nil {
			t.Close()
		}
	}
	m.FilePanels = m.FilePanels[:1]
	m.FocusedPanelIndex = 0
	m.FilePanels[0].IsFocused = true
	m.updateChildComponentWidth()
	return m.ensurePreviewDimensionsSync()
}

func (m *Model) ToggleFilePreviewPanel() tea.Cmd {
	m.FilePreview.ToggleOpen()
	m.updateChildComponentWidth()
	return m.ensurePreviewDimensionsSync()
}

func (m *Model) UpdatePreviewPanel(msg preview.UpdateMsg) tea.Cmd {
	selectedItem := m.GetFocusedFilePanel().GetFocusedItemPtr()
	if selectedItem == nil {
		slog.Debug("Panel empty or cursor invalid. Ignoring FilePreviewUpdateMsg")
		return nil
	}
	if selectedItem.Location != msg.GetLocation() {
		slog.Debug("FilePreviewUpdateMsg for older files. Ignoring",
			"curLocation", selectedItem.Location, "msgLocation", msg.GetLocation())
		return nil
	}

	if m.ExpectedPreviewWidth != msg.GetContentWidth() ||
		m.Height != msg.GetContentHeight() {
		slog.Debug("FilePreviewUpdateMsg for older dimensions. Ignoring",
			"curW", m.ExpectedPreviewWidth, "curH", m.Height,
			"msgW", msg.GetContentWidth(), "msgH", msg.GetContentHeight())
		return nil
	}
	m.FilePreview.Apply(msg)

	// For Kitty images, transmit image data directly to the terminal
	if raw := msg.GetRawTransmit(); raw != "" {
		return tea.Raw(raw)
	}
	return nil
}

func (m *Model) GetFilePreviewCmd(forcePreviewRender bool) tea.Cmd {
	if !m.FilePreview.IsOpen() {
		return nil
	}
	panel := m.GetFocusedFilePanel()
	if panel.EmptyOrInvalid() {
		// Sync call because this will be fast
		m.FilePreview.SetEmptyWithDimensions(m.ExpectedPreviewWidth, m.Height)
		return nil
	}
	selectedItem := panel.GetFocusedItem()
	if m.FilePreview.GetLocation() == selectedItem.Location && !forcePreviewRender {
		return nil
	}

	m.FilePreview.SetLocation(selectedItem.Location)
	m.FilePreview.SetLoading()

	// HACK!!!. fileModel must not be aware of other dimensions. but...
	// Unfortunately, previewPanel isn't completely 'under' fileModel
	// Note: Must save the dimensions for the closure of the Cmd to avoid
	// problems
	width := m.ExpectedPreviewWidth
	// The preview is the leftmost panel and the sidebar is on the right
	fullModalWidth := width
	height := m.Height

	reqCnt := m.ioReqCnt
	m.ioReqCnt++
	slog.Debug("Submitting file preview render request", "id", reqCnt,
		"path", selectedItem.Location, "w", width, "h", height)

	return func() tea.Msg {
		content, rawTransmit := m.FilePreview.RenderWithPath(selectedItem.Location, width, height, fullModalWidth)
		return preview.NewUpdateMsg(selectedItem.Location, content, rawTransmit,
			width, height, reqCnt)
	}
}

func (m *Model) ToggleDotFile() {
	m.DisplayDotFiles = !m.DisplayDotFiles
	m.UpdateFilePanelsIfNeeded(true)
}

func (m *Model) UpdateFilePanelsIfNeeded(force bool) {
	for i := range m.FilePanels {
		// A finished reload ends the refresh
		m.FilePanels[i].UpdateElementsIfNeeded(force || m.FilePanels[i].RefreshFinished(), m.DisplayDotFiles)
	}
}

// statLocation works for both local and remote locations
func statLocation(location string) (os.FileInfo, error) { //nolint:unparam // consistent signature
	if remote.IsPath(location) {
		info, err := remote.StatCached(location)
		if errors.Is(err, remote.ErrLoading) {
			// Not known yet. The panel shows the error if it turns out wrong.
			return nil, nil //nolint:nilnil // intentionally unknown
		}
		return info, err
	}
	return os.Stat(location)
}
