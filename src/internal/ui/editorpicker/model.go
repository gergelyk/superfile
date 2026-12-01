// Package editorpicker is a small modal for choosing the editor to open an item with.
package editorpicker

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"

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
	// Labels are the keys that select the items, instead of numbers. An empty label means no key.
	Labels []string
	// Details are shown dimmed in a second column. The cursor row is highlighted instead of marked.
	Details   []string
	Highlight bool
	// Side holds, for every item, the lines shown in a column on the left of the list while it is under the cursor
	Side      [][]string
	sideWidth int
	// SearchOn shows a search line, in the style of the file panel, under the title
	SearchOn   bool
	SearchText string
	Searching  bool
	// Hint is shown in the bottom border, before the item count
	Hint string
}

// maxPreviewRows limits how many preview lines are shown at once
const maxPreviewRows = 12

// maxVisibleItems limits how many items are listed at once, the list scrolls with the cursor
const maxVisibleItems = 15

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
	m.Hint = ""
	m.Items = items
	m.Cursor = 0
	m.Previews = nil
	m.previewRows = 0
	m.ZeroBased = false
	m.Labels = nil
	m.Details = nil
	m.Highlight = false
	m.Side = nil
	m.SearchOn, m.SearchText = false, ""
	m.Width = minWidth
	for _, it := range items {
		m.Width = max(m.Width, len([]rune(it))+common.BorderPadding+common.InnerPadding+4) //nolint:mnd // number prefix
	}
	m.Height = min(len(items), maxVisibleItems) + 2 //nolint:mnd // title and spacer
}

// SetColumns makes the items selectable with the labels, adds the dimmed details column
// and highlights the row under the cursor
func (m *Model) SetColumns(labels, details []string) {
	m.Labels, m.Details, m.Highlight = labels, details, true
	m.Width = max(minWidth, m.rowWidth()+common.BorderPadding+common.InnerPadding)
}

// SetSplit shows the list on the right and the lines of the item under the cursor on the left.
// The lines are wrapped. The modal is totalWidth wide at most.
func (m *Model) SetSplit(side [][]string, totalWidth int) {
	m.Side = side
	m.Width = max(minWidth, totalWidth)
	m.sideWidth = (m.Width - common.BorderPadding) * 11 / 20 //nolint:mnd // a bit over half
	m.Height = maxVisibleItems + 2                           //nolint:mnd // title and spacer
	for i, it := range m.Items {
		m.Items[i] = ansi.Truncate(it, m.listWidth()-1, "...")
	}
}

func (m *Model) listWidth() int {
	return max(m.Width-common.BorderPadding-m.sideWidth-1, 1)
}

// renderSplit renders the lines of the current item on the left and the visible part of the list on the right
func (m *Model) renderSplit(sb *strings.Builder) {
	var side []string
	if m.Cursor < len(m.Side) {
		for _, l := range m.Side[m.Cursor] {
			side = append(side, strings.Split(ansi.Wrap(l, m.sideWidth-1, ""), "\n")...)
		}
	}
	start, end := m.window()
	listWidth := m.listWidth()
	for row := range maxVisibleItems {
		left := ""
		if row < len(side) {
			left = side[row]
		}
		sb.WriteString(common.ModalStyle.Render(" ") + left +
			common.ModalStyle.Render(strings.Repeat(" ", max(m.sideWidth-1-ansi.StringWidth(left), 0))))
		sb.WriteString(common.ModalStyle.Render("│"))
		i := start + row
		if i >= end {
			sb.WriteString(common.ModalStyle.Render(strings.Repeat(" ", listWidth)) + "\n")
			continue
		}
		base := common.ModalStyle
		if i == m.Cursor {
			if bg := common.ModalCursorRowBackground(); bg != nil {
				base = base.Background(bg)
			}
		}
		// The first word is dimmed, it is the hash of the commit
		head, rest, _ := strings.Cut(m.Items[i], " ")
		dim := base.Faint(true)
		if c := common.DimmedColor(common.ModalFGColor, common.ModalBGColor); c != nil {
			dim = base.Foreground(c)
		}
		used := 1 + ansi.StringWidth(m.Items[i])
		sb.WriteString(base.Render(" ") + dim.Render(head) + base.Render(" "+rest+
			strings.Repeat(" ", max(listWidth-used, 0))) + "\n")
	}
}

// SelectLabel moves the cursor to the item with the label. It reports whether there is such an item.
func (m *Model) SelectLabel(label string) bool {
	if label == "" {
		return false
	}
	for i, l := range m.Labels {
		if l == label && i < len(m.Items) {
			m.Cursor = i
			return true
		}
	}
	return false
}

func (m *Model) nameWidth() int {
	w := 0
	for _, it := range m.Items {
		w = max(w, ansi.StringWidth(it))
	}
	return w
}

func (m *Model) detailWidth() int {
	w := 0
	for _, d := range m.Details {
		w = max(w, ansi.StringWidth(d))
	}
	return w
}

// rowWidth is the width of the text of a row of the highlighted list
func (m *Model) rowWidth() int {
	const labelWidth, gaps = 4, 4 // " a. " and spaces around the details
	return labelWidth + m.nameWidth() + gaps + m.detailWidth()
}

// renderHighlighted renders the list with the label, the name and the dimmed detail of every item
func (m *Model) renderHighlighted(sb *strings.Builder) {
	start, end := m.window()
	contentWidth := max(m.Width-common.BorderPadding, 1)
	nameWidth := m.nameWidth()
	for i := start; i < end; i++ {
		it := m.Items[i]
		base := common.ModalStyle
		if i == m.Cursor {
			if bg := common.ModalCursorRowBackground(); bg != nil {
				base = base.Background(bg)
			}
		}
		dim := base.Faint(true)
		if c := common.DimmedColor(common.ModalFGColor, common.ModalBGColor); c != nil {
			dim = base.Foreground(c)
		}
		label := ""
		if i < len(m.Labels) && m.Labels[i] != "" {
			label = m.Labels[i] + "."
		}
		head := fmt.Sprintf(" %-2s %s%s", label, it, strings.Repeat(" ", nameWidth-ansi.StringWidth(it)))
		detail := ""
		if i < len(m.Details) {
			detail = "  " + m.Details[i]
		}
		pad := max(contentWidth-ansi.StringWidth(head)-ansi.StringWidth(detail), 0)
		sb.WriteString(base.Render(head) + dim.Render(detail) + base.Render(strings.Repeat(" ", pad)) + "\n")
	}
}

// window returns the range of the items that are listed, which keeps the cursor in view
func (m *Model) window() (int, int) {
	if len(m.Items) <= maxVisibleItems {
		return 0, len(m.Items)
	}
	start := min(max(m.Cursor-maxVisibleItems/2, 0), len(m.Items)-maxVisibleItems)
	return start, start + maxVisibleItems
}

func (m *Model) Close()       { m.open = false }
func (m *Model) IsOpen() bool { return m.open }

func (m *Model) ListUp() {
	if m.Cursor > 0 {
		m.Cursor--
	} else if m.Side == nil {
		m.Cursor = len(m.Items) - 1
	}
}

func (m *Model) ListDown() {
	if m.Cursor < len(m.Items)-1 {
		m.Cursor++
	} else if m.Side == nil {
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
	if m.SearchOn {
		sb.WriteString(m.renderSearchLine() + "\n")
	}
	switch {
	case m.Side != nil:
		m.renderSplit(&sb)
	case m.Highlight:
		m.renderHighlighted(&sb)
	default:
		start, end := m.window()
		for i := start; i < end; i++ {
			it := m.Items[i]
			cursor := " "
			if i == m.Cursor {
				cursor = common.FilePanelCursorStyle.Render(icon.Cursor)
			}
			sb.WriteString(cursor + common.ModalStyle.Render(fmt.Sprintf(" %d. %s", m.number(i), it)) + "\n")
		}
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
	bottomBorder := m.footerBorder()
	return common.SortOptionsModalBorderStyle(m.Height, m.Width, bottomBorder).Render(sb.String())
}

func (m *Model) renderSearchLine() string {
	prompt := common.FilePanelTopDirectoryIconStyle.Render(icon.Search + icon.Space)
	cursor := ""
	if m.Searching {
		cursor = "\u2588"
	}
	text := common.ModalStyle.Render(m.SearchText + cursor)
	if m.SearchText == "" && !m.Searching {
		text = common.ModalStyle.Faint(true).Render("Search (/)")
	}
	return ansi.Truncate(" "+prompt+text, max(m.Width-common.BorderPadding, 1), "")
}

// footerBorder is the bottom border with the hint and the item count
func (m *Model) footerBorder() string {
	count := fmt.Sprintf("%d/%d", m.Cursor+1, len(m.Items))
	width := m.Width - common.BorderPadding
	if m.Hint == "" {
		return common.GenerateFooterBorder(count, width)
	}
	hint := common.Config.BorderMiddleRight + m.Hint + common.Config.BorderMiddleLeft
	return common.GenerateFooterBorder(
		count,
		width-ansi.StringWidth(hint)-3, //nolint:mnd // borders around the hint
	) +
		common.Config.BorderBottom + hint
}
