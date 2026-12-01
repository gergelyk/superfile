package clipboard

import (
	"log/slog"
	"os"
	"slices"
	"strconv"

	"github.com/yorukot/superfile/src/internal/archive"
	"github.com/yorukot/superfile/src/internal/common"
	"github.com/yorukot/superfile/src/internal/remote"
	"github.com/yorukot/superfile/src/internal/ui"
)

const minFullTitleWidth = 30

// The fact that its visible in UI or not, is controlled by the main model
type Model struct {
	width  int
	height int
	items  copyItems
	cursor int
}

// Copied items
type copyItems struct {
	items []string
	cut   bool
}

func (m *Model) SetDimensions(width int, height int) {
	m.width = width
	m.height = height
}

func (m *Model) Render(focused bool) string {
	mode := "Copied"
	if m.items.cut {
		mode = "Cut"
	}
	title := "Clipboard (" + mode + ")"
	if m.width < minFullTitleWidth {
		title = mode
	}
	r := ui.ClipboardRenderer(m.height, m.width, focused, title)
	viewHeight := m.height - common.BorderPadding
	viewWidth := m.width - common.InnerPadding
	total := len(m.items.items)
	if total == 0 {
		r.AddLines("", common.ClipboardNoneText)
		return r.Render()
	}
	m.clampCursor()
	start := 0
	if m.cursor >= viewHeight-1 {
		start = m.cursor - viewHeight + 2 //nolint:mnd // keep room for the overflow line
	}
	if total-start <= viewHeight {
		start = max(0, total-viewHeight)
	}
	for i := start; i < total && i < start+viewHeight; i++ {
		if i == start+viewHeight-1 && i != total-1 {
			r.AddLines(strconv.Itoa(total-i) + " items left....")
			continue
		}
		// TODO: Avoid Lstat during render for performance
		lstat := os.Lstat
		if remote.IsPath(m.items.items[i]) {
			lstat = remote.LstatCached
		}
		isDir, isLink := false, false
		fileInfo, err := lstat(m.items.items[i])
		if err != nil {
			slog.Error("Clipboard render function get item state ", "error", err)
			if !focused {
				continue
			}
		} else {
			isLink = fileInfo.Mode()&os.ModeSymlink != 0
			isDir = fileInfo.IsDir()
		}
		r.AddLines(common.ClipboardPrettierName(m.items.items[i],
			viewWidth, isDir, isLink, focused && i == m.cursor))
	}
	return r.Render()
}

func (m *Model) clampCursor() {
	m.cursor = max(0, min(m.cursor, len(m.items.items)-1))
}

func (m *Model) ListUp() {
	m.cursor--
	m.clampCursor()
}

func (m *Model) ListDown() {
	m.cursor++
	m.clampCursor()
}

// RemoveSelected drops the item under the cursor
func (m *Model) RemoveSelected() {
	if len(m.items.items) == 0 {
		return
	}
	m.clampCursor()
	m.items.items = slices.Delete(m.items.items, m.cursor, m.cursor+1)
	m.clampCursor()
}

func (m *Model) SetCut(cut bool) {
	m.items.cut = cut
}

// AddUnique appends locations that are not in the clipboard yet
func (m *Model) AddUnique(locations ...string) {
	for _, l := range locations {
		if !slices.Contains(m.items.items, l) {
			m.items.items = append(m.items.items, l)
		}
	}
}

func (m *Model) IsCut() bool {
	return m.items.cut
}

func (m *Model) Reset(cut bool) {
	m.items.cut = cut
	m.items.items = m.items.items[:0]
}

func (m *Model) Add(location string) {
	m.items.items = append(m.items.items, location)
}

func (m *Model) SetItems(items []string) {
	m.items.items = make([]string, len(items))
	copy(m.items.items, items)
}

func (m *Model) pruneInaccessibleItems() {
	m.items.items = slices.DeleteFunc(m.items.items, func(item string) bool {
		if remote.IsPath(item) {
			return !remote.Known(item)
		}
		if archive.Contains(item) {
			return !archive.Exists(item)
		}
		_, err := os.Lstat(item)
		return err != nil
	})
}

func (m *Model) GetItems() []string {
	// return a copy to prevent external mutation
	items := make([]string, len(m.items.items))
	copy(items, m.items.items)
	return items
}

// Use this to use a copy that is in sync with current state of filesystem
func (m *Model) PruneInaccessibleItemsAndGet() []string {
	// Clipboard items might becomes outdated with
	// externally/interally triggered changes
	m.pruneInaccessibleItems()
	return m.GetItems()
}

func (m *Model) Len() int {
	return len(m.items.items)
}

func (m *Model) GetWidth() int {
	return m.width
}

func (m *Model) GetHeight() int {
	return m.height
}

func (m *Model) GetFirstItem() string {
	if len(m.items.items) == 0 {
		return ""
	}
	return m.items.items[0]
}
