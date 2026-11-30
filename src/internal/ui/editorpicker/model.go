// Package editorpicker is a small modal for choosing the editor to open an item with.
package editorpicker

import (
	"fmt"
	"strings"

	"github.com/yorukot/superfile/src/config/icon"
	"github.com/yorukot/superfile/src/internal/common"
)

const minWidth = 30

type Model struct {
	open   bool
	Title  string
	Items  []string
	Cursor int
	Width  int
	Height int
	// Previews optionally holds, for every item, lines shown below the list while it is under the cursor
	Previews [][]string
	// ZeroBased numbers the items from 0 instead of 1
	ZeroBased   bool
	previewRows int
}

// maxPreviewRows limits how many preview lines are shown at once
const maxPreviewRows = 12

// SetPreviews attaches preview lines to the items and resizes the modal to fit them
func (m *Model) SetPreviews(previews [][]string) {
	m.Previews = previews
	m.previewRows = 0
	for _, lines := range previews {
		m.previewRows = max(m.previewRows, min(len(lines), maxPreviewRows+1))
		for _, l := range lines {
			m.Width = max(m.Width, len([]rune(l))+common.BorderPadding+common.InnerPadding+1)
		}
	}
	if m.previewRows > 0 {
		m.Height += m.previewRows + 1
	}
}

func (m *Model) Open(title string, items []string) {
	m.open = true
	m.Title = title
	m.Items = items
	m.Cursor = 0
	m.Previews = nil
	m.previewRows = 0
	m.ZeroBased = false
	m.Width = minWidth
	for _, it := range items {
		m.Width = max(m.Width, len([]rune(it))+common.BorderPadding+common.InnerPadding+4) //nolint:mnd // number prefix
	}
	m.Height = len(items) + 2 //nolint:mnd // title and spacer
}

func (m *Model) Close()       { m.open = false }
func (m *Model) IsOpen() bool { return m.open }

func (m *Model) ListUp() {
	if m.Cursor > 0 {
		m.Cursor--
	} else {
		m.Cursor = len(m.Items) - 1
	}
}

func (m *Model) ListDown() {
	if m.Cursor < len(m.Items)-1 {
		m.Cursor++
	} else {
		m.Cursor = 0
	}
}

// pageStep is the number of items the cursor moves on page up and page down
const pageStep = 5

// PageUp moves the cursor up by a page, without wrapping
func (m *Model) PageUp() { m.Cursor = max(m.Cursor-pageStep, 0) }

// PageDown moves the cursor down by a page, without wrapping
func (m *Model) PageDown() { m.Cursor = min(m.Cursor+pageStep, len(m.Items)-1) }

// number returns the number shown for the item
func (m *Model) number(idx int) int {
	if m.ZeroBased {
		return idx
	}
	return idx + 1
}

// SelectNumber moves the cursor to the item with the number n. It reports whether n is valid.
func (m *Model) SelectNumber(n int) bool {
	idx := n - 1
	if m.ZeroBased {
		idx = n
	}
	if idx < 0 || idx >= len(m.Items) {
		return false
	}
	m.Cursor = idx
	return true
}

func (m *Model) Render() string {
	var sb strings.Builder
	sb.WriteString(common.ModalTitleStyle.Render(" "+m.Title) + "\n\n")
	for i, it := range m.Items {
		cursor := " "
		if i == m.Cursor {
			cursor = common.FilePanelCursorStyle.Render(icon.Cursor)
		}
		sb.WriteString(cursor + common.ModalStyle.Render(fmt.Sprintf(" %d. %s", m.number(i), it)) + "\n")
	}
	if m.previewRows > 0 && m.Cursor < len(m.Previews) {
		sb.WriteString("\n")
		lines := m.Previews[m.Cursor]
		for i := range min(len(lines), m.previewRows) {
			if i == maxPreviewRows {
				sb.WriteString(common.ModalStyle.Render(fmt.Sprintf(" ... %d more", len(lines)-maxPreviewRows)) + "\n")
				break
			}
			sb.WriteString(common.ModalStyle.Render(" "+lines[i]) + "\n")
		}
	}
	bottomBorder := common.GenerateFooterBorder(
		fmt.Sprintf("%d/%d", m.Cursor+1, len(m.Items)), m.Width-common.BorderPadding)
	return common.SortOptionsModalBorderStyle(m.Height, m.Width, bottomBorder).Render(sb.String())
}
