package filepanel

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/yorukot/superfile/src/config/icon"
	"github.com/yorukot/superfile/src/internal/common"
	"github.com/yorukot/superfile/src/internal/remote"
	"github.com/yorukot/superfile/src/internal/ui"
	"github.com/yorukot/superfile/src/internal/ui/rendering"
	"github.com/yorukot/superfile/src/internal/ui/sortmodel"
)

/*
- TODO: Write File Panel Specific unit test
  - Individual panel resizes
  - Footer content of filepanel changes due to resizing
  - i Only mode icons remains on smaller
  - ii Other things that change too
  - Other panels like clipboard and metadata's content changes too on resize
*/
// PanelNumberLabel returns the label shown on the panel's top border for the
// panel at the given zero-based index: "1".."9", then "0" for the tenth panel.
func PanelNumberLabel(index int) string {
	const labelCount = 10
	if index < 0 || index >= labelCount {
		return ""
	}
	return strconv.Itoa((index + 1) % labelCount)
}

func (m *Model) Render(focused bool, index int) string {
	r := ui.FilePanelRenderer(m.height, m.width, focused)
	r.SetBorderTopRightLabel(PanelNumberLabel(index))
	r.SetBorderTitleCentered(m.getTitleText())

	m.renderTopBar(r)
	m.renderSearchBar(r)
	m.renderFooter(r, m.SelectedCount())
	if m.NeedRenderHeaders() {
		m.renderColumnHeaders(r)
	}
	m.renderFileEntries(r)
	return r.Render()
}

func (m *Model) renderTopBar(r *rendering.Renderer) {
	// TODO - Add ansitruncate left in renderer and remove truncation here
	shown, iconColor := m.Location, ""
	if h, rel, ok := remote.Split(m.Location); ok {
		shown, iconColor = rel, targetIconColor(h)
	}
	truncatedPath := common.TruncateTextBeginning(shown, m.GetContentWidth()-common.InnerPadding, "...")
	dirIcon := common.FilePanelTopDirectoryIcon
	if iconColor != "" {
		dirIcon = common.FilePanelTopDirectoryIconStyle.Foreground(lipgloss.Color(iconColor)).
			Render(" " + icon.Directory + icon.Space)
	}
	r.AddLines(dirIcon + common.FilePanelTopPathStyle.Render(truncatedPath))
	r.AddSection()
}

//nolint:gochecknoglobals // shared app state
var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

const spinnerFrameDuration = 100 * time.Millisecond

// Colors of the folder icon of panels on the different kinds of targets
const (
	remoteIconColor = "#f7768e"
	dockerIconColor = "#bb9af7"
)

func targetIconColor(h remote.Host) string {
	if h.IsDocker() {
		return dockerIconColor
	}
	return remoteIconColor
}

// inBookmark tells whether the panel is still inside the bookmark that it was opened from
func (m *Model) inBookmark() bool {
	if m.BookmarkName == "" || m.BookmarkLocation == "" {
		return false
	}
	base := strings.TrimSuffix(m.BookmarkLocation, "/")
	return m.Location == m.BookmarkLocation || strings.HasPrefix(m.Location, base+"/")
}

// getTitleText shows the loading state and the bookmark name of a remote panel, or the free space of
// a local one
func (m *Model) getTitleText() string {
	if !remote.IsPath(m.Location) {
		return m.getFreeSpaceText()
	}
	loading, cached := remote.DirStatus(m.Location)
	var parts []string
	if loading {
		frame := int(time.Now().UnixMilli()/spinnerFrameDuration.Milliseconds()) % len(spinnerFrames)
		parts = append(parts, spinnerFrames[frame])
	} else if m.inBookmark() {
		parts = append(parts, m.BookmarkName)
	}
	if cached {
		parts = append(parts, "(cached)")
	}
	return strings.Join(parts, " ")
}

// getFreeSpaceText returns text like "12.3 GiB free" for the filesystem of the panel's location.
func (m *Model) getFreeSpaceText() string {
	if m.freeSpaceLocation == m.Location && time.Since(m.freeSpaceUpdated) < freeSpaceRefreshInterval {
		return m.freeSpaceText
	}
	m.freeSpaceLocation = m.Location
	m.freeSpaceUpdated = time.Now()
	m.freeSpaceText = ""
	if free, ok := getFreeSpace(m.Location); ok {
		m.freeSpaceText = common.FormatFileSize(int64(min(free, math.MaxInt64))) + " free" //nolint:gosec // clamped
	}
	return m.freeSpaceText
}

func (m *Model) renderSearchBar(r *rendering.Renderer) {
	// Indented like the icons of the files, which depends on the select boxes and the suffix column
	indent := emptyCursor + " " + strings.Repeat(" ", ansi.StringWidth(m.renderSelectBox(false)))
	if common.SuffixMode == common.SuffixLeft {
		extWidth, _ := m.visibleSuffixLayout()
		indent += strings.Repeat(" ", extWidth+1)
	}
	r.AddLines(ansi.Truncate(indent+m.SearchSel.View(m.SearchBar), max(m.GetContentWidth(), 1), ""))
}

// TODO : Unit test this
func (m *Model) renderFooter(r *rendering.Renderer, selectedCount uint) {
	sortLabel, sortIcon := m.getSortInfo()
	modeLabel, modeIcon := m.getPanelModeInfo(selectedCount)
	cursorStr := m.getCursorString()

	if common.Config.Nerdfont {
		sortLabel = sortIcon + icon.Space + sortLabel
		modeLabel = modeIcon + icon.Space + modeLabel
	} else {
		// TODO : Figure out if we can set icon.Space to " " if nerdfont is false
		// That would simplify code
		sortLabel = sortIcon + " " + sortLabel
	}

	if common.Config.ShowPanelFooterInfo {
		r.SetBorderInfoItems(sortLabel, modeLabel, cursorStr)
		if r.AreInfoItemsTruncated() {
			r.SetBorderInfoItems(sortIcon, modeIcon, cursorStr)
		}
	} else {
		r.SetBorderInfoItems(cursorStr)
	}
}

func (m *Model) renderColumnHeaders(r *rendering.Renderer) {
	var builder strings.Builder
	for _, column := range m.displayColumns() {
		builder.WriteString(column.RenderHeader())
	}
	r.AddLines(builder.String())
}

func (m *Model) renderFileEntries(r *rendering.Renderer) {
	if m.Empty() {
		m.renderCenteredText(r, m.emptyText())
		return
	}
	end := min(m.renderIndex+m.PanelElementHeight(), m.ElemCount())
	columns := m.displayColumns()

	for itemIndex := m.renderIndex; itemIndex < end; itemIndex++ {
		if m.Renaming && itemIndex == m.GetCursor() {
			r.AddLines(m.renderRenameInput())
			continue
		}
		var builder strings.Builder
		for _, column := range columns {
			colData := column.Render(itemIndex)
			builder.WriteString(colData)
		}
		r.AddLines(builder.String())
	}
}

func (m *Model) getSortInfo() (string, string) {
	iconStr := icon.SortAsc
	if m.SortReversed {
		iconStr = icon.SortDesc
	}
	return sortmodel.SortOptionsShortStr[m.SortKind], iconStr
}

func (m *Model) getPanelModeInfo(selectedCount uint) (string, string) {
	switch m.PanelMode {
	case BrowserMode:
		return "Browser", icon.Browser
	case SelectMode:
		return "Select" + icon.Space + fmt.Sprintf("(%d)", selectedCount), icon.Select
	default:
		return "", ""
	}
}

func (m *Model) getCursorString() string {
	cursor := m.GetCursor()
	if !m.Empty() {
		cursor++ // Convert to 1-based
	}
	return fmt.Sprintf("%d/%d", cursor, m.ElemCount())
}

func (m *Model) renderSelectBox(isSelected bool) string {
	if !common.Config.ShowSelectIcons || !common.Config.Nerdfont || m.PanelMode != SelectMode {
		return ""
	}

	if m.IsFocused {
		if isSelected {
			return common.CheckboxCheckedFocused
		}
		return common.CheckboxEmptyFocused
	}
	if isSelected {
		return common.CheckboxChecked
	}
	return common.CheckboxEmpty
}

// Checks whether a panel needs re-render due to being invalid or due to directory change
func (m *Model) NeedsReRender() bool {
	if !m.EmptyOrInvalid() {
		return filepath.Dir(m.GetFirstElement().Location) != m.Location
	}
	return true
}

// renameInputPrefix is what a normal row has before the name, so that the edited name stays in place
func (m *Model) renameInputPrefix() string {
	elem := m.GetFocusedItem()
	isLink := elem.Info != nil && elem.Info.Mode()&os.ModeSymlink != 0
	iconStyle := common.GetElementIcon(elem.Name, elem.Directory && !isLink, isLink, common.Config.Nerdfont)
	prefix := common.FilePanelCursorStyle.Render(emptyCursor+" ") + m.renderSelectBox(m.CheckSelected(elem.Location))
	if common.SuffixMode == common.SuffixLeft {
		extWidth, _ := m.visibleSuffixLayout()
		prefix += common.ModalStyle.Render(strings.Repeat(" ", extWidth+1))
	}
	return prefix + common.StringColorRender(lipgloss.Color(iconStyle.Color), common.ModalBGColor).
		Background(common.ModalBGColor).Render(iconStyle.Icon+"  ")
}

func (m *Model) renderRenameInput() string {
	prefix := m.renameInputPrefix()
	m.Rename.SetWidth(max(1, m.GetContentWidth()-ansi.StringWidth(prefix)-1))
	if !m.RenameSelected {
		return prefix + common.ViewInput(m.Rename)
	}
	runes := []rune(m.Rename.Value())
	end := min(m.RenameSelectEnd, len(runes))
	return prefix + common.RenameSelectionStyle.Render(string(runes[:end])) +
		common.ModalInputStyle(true).Render(string(runes[end:]))
}

// renderCenteredText places a one line message in the middle of the entries area
func (m *Model) renderCenteredText(r *rendering.Renderer, text string) {
	text = strings.TrimLeft(ansi.Strip(text), " ")
	width := m.GetContentWidth()
	pad := max(0, (width-ansi.StringWidth(text))/2) //nolint:mnd // half of the free space
	top := max(0, (m.PanelElementHeight()-1)/2)     //nolint:mnd // half of the free space
	for range top {
		r.AddLines("")
	}
	r.AddLines(common.FilePanelStyle.Render(strings.Repeat(" ", pad) + text))
}

// emptyText tells why the panel has no elements
func (m *Model) emptyText() string {
	if remote.IsPath(m.Location) {
		switch {
		case !remote.DirKnown(m.Location):
			return common.FilePanelLoadingText
		case remote.DirErr(m.Location) != nil:
			return common.FilePanelNoneText
		}
		return common.FilePanelEmptyText
	}
	if info, err := os.Stat(m.Location); err == nil && info.IsDir() {
		return common.FilePanelEmptyText
	}
	return common.FilePanelNoneText
}
