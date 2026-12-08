package filepanel

import (
	"time"

	"github.com/yorukot/superfile/src/internal/remote"
)

const refreshTimeout = 30 * time.Second

// anchor is the position of the cursor before the elements are replaced
type anchor struct {
	location string
	index    int
	offset   int
}

// captureAnchor remembers the item under the cursor of a remote panel and its row in the view
func (m *Model) captureAnchor() *anchor {
	if !remote.IsPath(m.Location) || m.cursor < 0 || m.cursor >= len(m.element) {
		return nil
	}
	return &anchor{m.element[m.cursor].Location, m.cursor, m.cursor - m.renderIndex}
}

// restoreAnchor puts the cursor back on the same item, on the same row of the view. If the item is
// gone, the cursor keeps its index.
func (m *Model) restoreAnchor(a *anchor) {
	if a == nil || len(m.element) == 0 {
		return
	}
	idx := m.FindElementIndexByLocation(a.location)
	if idx < 0 {
		idx = min(a.index, len(m.element)-1)
	}
	m.cursor = idx
	m.renderIndex = max(0, idx-a.offset)
	// Keep the cursor inside the view if the panel got smaller
	m.renderIndex = max(m.renderIndex, idx-m.PanelElementHeight()+1)
}

// BeginRefresh marks the panel as refreshing until the reload of its remote directory is done
func (m *Model) BeginRefresh() {
	if !remote.IsPath(m.Location) {
		return
	}
	m.refreshing = true
	m.refreshUntil = time.Now().Add(refreshTimeout)
}

// Refreshing tells whether a remote directory of the panel is reloaded after a change.
// Operations on the remote file system must wait for it.
func (m *Model) Refreshing() bool {
	return m.refreshing && remote.IsPath(m.Location) && time.Now().Before(m.refreshUntil)
}

// RefreshFinished tells whether the panel is marked as refreshing but the reload has ended
func (m *Model) RefreshFinished() bool {
	return m.refreshing && !m.reloading()
}

func (m *Model) reloading() bool {
	if !m.Refreshing() {
		return false
	}
	loading, _ := remote.DirStatus(m.Location)
	return loading
}
