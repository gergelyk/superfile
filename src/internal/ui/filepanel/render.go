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
	"github.com/yorukot/superfile/src/internal/archive"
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
	r := ui.FilePanelRenderer(m.height, m.width, focused, index == 0)
	r.SetBorderTopRightLabel(PanelNumberLabel(index))
	r.SetBorderTitleCentered(m.getTitleText())

	m.renderTopBar(r)
	m.renderSearchBar(r)
	m.renderFooter(r, m.SelectedCount())
	if m.NeedRenderHeaders() {
		m.renderColumnHeaders(r)
	}
	count := m.renderFileEntries(r)
	m.renderStatusRow(r, count)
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
	cursorStr := m.getCursorString()
	if m.PanelMode == SelectMode || selectedCount > 0 {
		cursorStr += fmt.Sprintf(" (%d)", selectedCount)
	}

	if common.Config.Nerdfont {
		sortLabel = sortIcon + icon.Space + sortLabel
	} else {
		// TODO : Figure out if we can set icon.Space to " " if nerdfont is false
		// That would simplify code
		sortLabel = sortIcon + " " + sortLabel
	}

	items := [][]string{{cursorStr}}
	if common.Config.ShowPanelFooterInfo {
		items = [][]string{{sortLabel, cursorStr}, {sortIcon, cursorStr}}
	}
	if flags := m.hiddenFlags(); flags != "" {
		for i := range items {
			items[i] = append([]string{flags}, items[i]...)
		}
	}
	for _, it := range items {
		r.SetBorderInfoItems(it...)
		if !r.AreInfoItemsTruncated() {
			break
		}
	}
}

func (m *Model) renderColumnHeaders(r *rendering.Renderer) {
	var builder strings.Builder
	for _, column := range m.displayColumns() {
		builder.WriteString(column.RenderHeader())
	}
	r.AddLines(builder.String())
}

// renderFileEntries adds the rows of the files and returns how many rows it added
func (m *Model) renderFileEntries(r *rendering.Renderer) int {
	if m.Empty() {
		return m.renderCenteredText(r, m.emptyText())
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
	return end - m.renderIndex
}

// hasStatusRow tells whether the panel has a row with the git status and the thumbnails.
// Inside a repository the row is there before the status arrives, so that the list does not change size.
func (m *Model) hasStatusRow() bool {
	return m.GitInfo != "" || m.GitMarkSpace || m.Thumbnails != ThumbnailsNone || m.archiveURI() != ""
}

// archiveURI is the location with a scheme when the panel is inside an archive or a database
func (m *Model) archiveURI() string {
	if uri := archive.URI(m.Location); uri != m.Location {
		return uri
	}
	return ""
}

// Colors of the thumbnails state, and the room around the git status and the filter
const (
	statusGap           = 2
	thumbsUpToDateColor = "#9ece6a"
	thumbsOutdatedColor = "#ff9e64"
	filterColor         = "#7dcfff"
)

// statusParts returns the thumbnails state for the left and the git status for the right of the status row
func (m *Model) statusParts(width int) (string, string) {
	style := lipgloss.NewStyle().Background(common.FilePanelBGColor)
	left := ""
	if m.Thumbnails != ThumbnailsNone {
		mark, color := "✓", thumbsUpToDateColor
		switch m.Thumbnails {
		case ThumbnailsOutdated:
			mark, color = "↻", thumbsOutdatedColor
		case ThumbnailsGenerating:
			frame := int(time.Now().UnixMilli()/spinnerFrameDuration.Milliseconds()) % len(spinnerFrames)
			mark, color = spinnerFrames[frame], thumbsOutdatedColor
		case ThumbnailsNone, ThumbnailsUpToDate:
		}
		text := style.Render(" Thumbnails ")
		if m.Thumbnails != ThumbnailsUpToDate {
			text = style.Foreground(lipgloss.Color(color)).Render(" Thumbnails ")
		}
		left = text + style.Foreground(lipgloss.Color(color)).Render(mark)
		if ansi.StringWidth(left) > width/2 {
			left = style.Render(" ") + style.Foreground(lipgloss.Color(color)).Render(mark)
		}
	}
	right := ""
	if m.GitInfo != "" {
		colored := colorGitInfo(m.GitInfo, style)
		right = ansi.Truncate(colored, max(width-ansi.StringWidth(left)-statusGap, 1), "...") + style.Render(" ")
	}
	if uri := m.archiveURI(); uri != "" && left == "" {
		room := max(width-ansi.StringWidth(right)-statusGap, 1)
		left = style.Render(" " + common.TruncateTextBeginning(uri, room-1, "..."))
	}
	return left, right
}

// filterText is the filter as shown in the panel, cut to the width
func (m *Model) filterText(width int) string {
	style := lipgloss.NewStyle().Background(common.FilePanelBGColor).Foreground(lipgloss.Color(filterColor))
	return style.Render(ansi.Truncate(" Filter: "+m.Filter+" ", max(width, 1), "..."))
}

// filterFitsStatusRow tells whether the filter fits between the thumbnails state and the git status
func (m *Model) filterFitsStatusRow(width int) bool {
	left, right := m.statusParts(width)
	free := width - ansi.StringWidth(left) - ansi.StringWidth(right)
	return ansi.StringWidth(m.filterText(width)) <= free
}

// statusRows is how many rows below the files the panel uses: the status row, and a row for the filter
// when it does not fit into the status row
func (m *Model) statusRows() int {
	switch {
	case m.Filter == "":
		return b2i(m.hasStatusRow())
	case !m.hasStatusRow():
		return 1
	case m.filterFitsStatusRow(m.GetContentWidth()):
		return 1
	default:
		return 2 //nolint:mnd // the filter row and the status row
	}
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// renderStatusRow pads the entries area and adds the rows below the files: the thumbnails state on the
// left, the filter in the middle and the branch and git status on the right
func (m *Model) renderStatusRow(r *rendering.Renderer, used int) {
	rows := m.statusRows()
	if rows == 0 {
		return
	}
	for range max(m.PanelElementHeight()-used, 0) {
		r.AddLines("")
	}
	width := m.GetContentWidth()
	style := lipgloss.NewStyle().Background(common.FilePanelBGColor)
	left, right := m.statusParts(width)
	middle := ""
	if m.Filter != "" {
		middle = m.filterText(width)
		if rows == 2 { //nolint:mnd // the filter has a row of its own
			pad := max(width-ansi.StringWidth(middle), 0)
			half := pad / 2 //nolint:mnd // centered
			r.AddLines(style.Render(strings.Repeat(" ", half)) + middle +
				style.Render(strings.Repeat(" ", pad-half)))
			middle = ""
		}
	}
	if !m.hasStatusRow() && middle == "" {
		return
	}
	// The filter is centered in the row when there is room, otherwise in the space that is left
	free := width - ansi.StringWidth(left) - ansi.StringWidth(right) - ansi.StringWidth(middle)
	before := max((width-ansi.StringWidth(middle))/2-ansi.StringWidth(left), 0)
	before = min(before, max(free, 0))
	after := max(free-before, 0)
	r.AddLines(left + style.Render(strings.Repeat(" ", before)) + middle +
		style.Render(strings.Repeat(" ", after)) + right)
}

// colorGitInfo colors the parts of the git status: the branch, ahead and behind, the counts of staged,
// modified, untracked and conflicted files, and the clean mark
func colorGitInfo(info string, base lipgloss.Style) string {
	colors := map[rune]string{
		'↑': "#7aa2f7", '↓': "#bb9af7", '+': "#9ece6a", '~': "#e0af68", '?': "#7dcfff", '!': "#f7768e", '✓': "#9ece6a",
	}
	words := strings.Split(info, " ")
	for i, w := range words {
		color, ok := colors[[]rune(w + " ")[0]]
		if !ok {
			color = "#bb9af7" // the icon and the name of the branch
		}
		words[i] = base.Foreground(lipgloss.Color(color)).Render(w)
	}
	return strings.Join(words, base.Render(" "))
}

func (m *Model) getSortInfo() (string, string) {
	iconStr := icon.SortAsc
	if m.SortReversed {
		iconStr = icon.SortDesc
	}
	return sortmodel.SortOptionsShortStr[m.SortKind], iconStr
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
func (m *Model) renderCenteredText(r *rendering.Renderer, text string) int {
	text = strings.TrimLeft(ansi.Strip(text), " ")
	width := m.GetContentWidth()
	pad := max(0, (width-ansi.StringWidth(text))/2) //nolint:mnd // half of the free space
	top := max(0, (m.PanelElementHeight()-1)/2)     //nolint:mnd // half of the free space
	for range top {
		r.AddLines("")
	}
	r.AddLines(common.FilePanelStyle.Render(strings.Repeat(" ", pad) + text))
	return top + 1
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

// hiddenFlags returns D when dotfiles are hidden, and G or g when the items ignored by git are hidden or dimmed
func (m *Model) hiddenFlags() string {
	flags := ""
	if m.DotFilesHidden {
		flags += "D"
	}
	switch m.IgnoredMode {
	case IgnoredHidden:
		flags += "G"
	case IgnoredDimmed:
		flags += "g"
	case IgnoredVisible:
	}
	return flags
}
