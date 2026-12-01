package filepanel

import (
	"image/color"
	"os"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/yorukot/superfile/src/internal/common"
	"github.com/yorukot/superfile/src/internal/ui/metadata"
)

// rowBG returns the background of a row. The row of the cursor has a gently highlighted one.
func (m *Model) rowBG(indexElement int) color.Color {
	if indexElement == m.GetCursor() && !m.SearchBar.Focused() {
		if highlighted := common.CursorRowBackground(); highlighted != nil {
			return highlighted
		}
	}
	return common.FilePanelBGColor
}

// The renderer for the mandatory first column in the file panel, with a name, a cursor, and a select option.
func (m *Model) renderFileName(indexElement int, columnWidth int) string {
	elem := m.GetElementAtIdx(indexElement)
	isSelected := m.CheckSelected(elem.Location)
	// The cursor row is marked by its background only
	cursor := emptyCursor

	selectBox := m.renderSelectBox(isSelected)

	// Calculate the actual prefix width for proper alignment
	gitMark := m.renderGitMark(elem.Name, indexElement)
	prefixWidth := ansi.StringWidth(cursor+" ") + ansi.StringWidth(selectBox) + ansi.StringWidth(gitMark)
	var mode os.FileMode
	if elem.Info != nil {
		mode = elem.Info.Mode()
	}
	if elem.Directory && mode&os.ModeSymlink == 0 {
		mode |= os.ModeDir
	}
	extWidth, stemWidth := m.visibleSuffixLayout()
	linkTarget := ""
	// The property column takes the room of the link target
	if mode&os.ModeSymlink != 0 && m.Property == "" {
		linkTarget, _ = os.Readlink(elem.Location)
	}
	renderedName := common.FilePanelItemRenderWithIcon(
		elem.Name,
		columnWidth-prefixWidth,
		mode,
		isSelected,
		m.rowBG(indexElement),
		extWidth,
		stemWidth,
		linkTarget,
		m.dirKind(elem),
		elem.Ignored,
	)
	return common.FilePanelCursorStyle.Background(m.rowBG(indexElement)).
		Render(cursor+" ") +
		selectBox + gitMark + renderedName
}

// dirKind returns what the directory contains, files have none
func (m *Model) dirKind(elem Element) common.DirKind {
	if !elem.Directory {
		return common.DirKindNone
	}
	return m.SpecialDirs[elem.Name]
}

// gitMarkWidth is the room of the git status mark, which is only there inside of a repository
func gitMarkWidth(m *Model) int {
	if !m.GitMarkSpace {
		return 0
	}
	return 2 //nolint:mnd // the status character and a space
}

// renderGitMark draws the git status of the item before its name
func (m *Model) renderGitMark(name string, indexElement int) string {
	if !m.GitMarkSpace {
		return ""
	}
	style := lipgloss.NewStyle().Background(m.rowBG(indexElement))
	mark, ok := m.GitMarks[name]
	if !ok {
		return style.Render("  ")
	}
	return style.Foreground(lipgloss.Color(mark.Color)).Render(mark.Char + " ")
}

// The renderer of delimiter spaces. It has a strict fixed size that depends only on the delimiter string.
func (m *Model) renderDelimiter(indexElement int, columnWidth int) string {
	isSelected := m.CheckSelected(m.GetElementAtIdx(indexElement).Location)
	return common.FilePanelItemRender(
		ColumnDelimiter,
		columnWidth,
		isSelected,
		m.rowBG(indexElement),
		lipgloss.Left,
	)
}

func (m *Model) renderFileSize(indexElement int, columnWidth int) string {
	elem := m.GetElementAtIdx(indexElement)
	isSelected := m.CheckSelected(elem.Location)
	sizeValue := common.FormatFileSizeAligned(elem.Info.Size())
	if elem.Info.IsDir() {
		sizeValue = ""
	}
	return common.FilePanelItemRender(
		sizeValue,
		columnWidth,
		isSelected,
		m.rowBG(indexElement),
		lipgloss.Right,
	)
}

// TODO: make time template configurable
func (m *Model) renderModifyTime(indexElement int, columnWidth int) string {
	elem := m.GetElementAtIdx(indexElement)
	isSelected := m.CheckSelected(elem.Location)
	modifyTime := elem.Info.ModTime().Format("2006-01-02 15:04")
	return common.FilePanelItemRender(
		modifyTime,
		columnWidth,
		isSelected,
		m.rowBG(indexElement),
		lipgloss.Right,
	)
}

func (m *Model) renderPermissions(indexElement int, columnWidth int) string {
	elem := m.GetElementAtIdx(indexElement)
	isSelected := m.CheckSelected(elem.Location)
	return common.FilePanelItemRender(
		elem.Info.Mode().String(),
		columnWidth,
		isSelected,
		m.rowBG(indexElement),
		lipgloss.Right,
	)
}

func (m *Model) renderProperty(indexElement int, columnWidth int) string {
	elem := m.GetElementAtIdx(indexElement)
	return common.FilePanelItemRenderDimmed(
		truncateWords(metadata.PropertyValue(elem.Location, elem.Info, m.Property), columnWidth),
		columnWidth,
		m.CheckSelected(elem.Location),
		m.rowBG(indexElement),
		lipgloss.Left,
	)
}

// truncateWords shortens text that is wider than width at a space, so that words are not cut.
// Brackets belong to the words. A first word that does not fit is left to the renderer.
func truncateWords(text string, width int) string {
	const ellipsis = "..."
	if ansi.StringWidth(text) <= width {
		return text
	}
	words := strings.Fields(strings.TrimSuffix(text, ellipsis))
	kept := ""
	for _, w := range words {
		next := strings.TrimSpace(kept + " " + w)
		if ansi.StringWidth(next+ellipsis) > width {
			break
		}
		kept = next
	}
	if kept == "" {
		return text
	}
	return kept + ellipsis
}

// SetProperty chooses the property shown in the additional column. Empty value removes the column.
func (m *Model) SetProperty(property string) {
	m.Property = property
	m.columns = m.makeColumns(common.Config.FilePanelExtraColumns, common.Config.FilePanelNamePercent)
}

func (cd *columnDefinition) Render(index int) string {
	return cd.columnRender(index, cd.Size)
}

func (cd *columnDefinition) RenderHeader() string {
	return common.FilePanelItemRender(
		cd.Name,
		cd.Size,
		false,
		common.FilePanelBGColor,
		cd.HeaderAlign,
	)
}

func (m *Model) makeColumns(columnThreshold int, fileNameRatio int) []columnDefinition {
	// TODO: make column set configurable
	// Note: May use a predefined slice for efficiency. This content is static
	extraColumns := []columnDefinition{
		{
			Name:         "Size",
			columnRender: m.renderFileSize,
			Size:         FileSizeColumnWidth,
			HeaderAlign:  lipgloss.Center,
		},
		{
			Name:         "Modify time",
			columnRender: m.renderModifyTime,
			Size:         ModifyTimeSizeColumnWidth,
			HeaderAlign:  lipgloss.Center,
		},
		{
			Name:         "Permission",
			columnRender: m.renderPermissions,
			Size:         PermissionsColumnWidth,
			HeaderAlign:  lipgloss.Center,
		},
	}
	maxColumns := min(columnThreshold, len(extraColumns))
	extra := extraColumns[0:maxColumns]
	if m.Property != "" {
		property := columnDefinition{
			Name:         m.Property,
			columnRender: m.renderProperty,
			Size:         PropertyColumnWidth,
			HeaderAlign:  lipgloss.Left,
			isProperty:   true,
		}
		// The property is more important than the other columns, so they give way to it
		for n := len(extra); n >= 0; n-- {
			if columns, ok := m.fitColumns(append(slices.Clone(extra[:n]), property), fileNameRatio); ok {
				return columns
			}
		}
	}
	columns, _ := m.fitColumns(extra, fileNameRatio)
	return columns
}

// fitColumns puts the name column and as many of the extra columns as there is space for.
// It reports whether all of them fit.
func (m *Model) fitColumns(extra []columnDefinition, fileNameRatio int) ([]columnDefinition, bool) {
	columns := []columnDefinition{
		{
			Name:         strings.Repeat(" ", ansi.StringWidth(emptyCursor+" ")) + "Name",
			columnRender: m.renderFileName,
			Size:         m.GetContentWidth(),
			HeaderAlign:  lipgloss.Left,
		},
	}

	minWidthForNameColumn := int(float64(m.GetContentWidth() * fileNameRatio / common.FileNameRatioMax))
	// Worst case (5 * 100 / 100) could evaluate to 5.0001
	// Hence, we need this check. Our constraints on Width and ratio guarantee it to be > 0 though
	minWidthForNameColumn = min(minWidthForNameColumn, m.GetContentWidth())

	for _, col := range extra {
		widthExtraColumn := ansi.StringWidth(ColumnDelimiter) + col.Size

		// This condition checks that can we borrow some width from first column for additional columns?
		if columns[0].Size-widthExtraColumn > minWidthForNameColumn {
			delimiterCol := columnDefinition{
				Name:         "",
				columnRender: m.renderDelimiter,
				Size:         ansi.StringWidth(ColumnDelimiter),
			}
			columns = append(columns, delimiterCol, col)
			columns[0].Size -= widthExtraColumn
		} else {
			return columns, false
		}
	}
	return columns, true
}

// nameLayout is the widest suffix, the widest name without suffix and the widest icon of all the elements
type nameLayout struct {
	valid                     bool
	location                  string
	mode                      common.SuffixPlacement
	extWidth, stemWidth, icon int
}

// layoutOfNames measures all the elements, not only the visible ones, so that the columns
// keep their widths while the list is scrolled. The result is kept until the elements change.
func (m *Model) layoutOfNames() nameLayout {
	if m.layout.valid && m.layout.mode == common.SuffixMode {
		return m.layout
	}
	l := nameLayout{valid: true, mode: common.SuffixMode, location: m.Location}
	for _, elem := range m.element {
		var mode os.FileMode
		if elem.Info != nil {
			mode = elem.Info.Mode()
		}
		if elem.Directory && mode&os.ModeSymlink == 0 {
			mode |= os.ModeDir
		}
		l.extWidth = max(l.extWidth, common.SuffixWidth(elem.Name, mode))
		stem, _ := common.SplitSuffix(elem.Name, mode)
		l.stemWidth = max(l.stemWidth, ansi.StringWidth(stem))
		style := common.GetElementIcon(elem.Name, elem.Directory, false, common.Config.Nerdfont)
		l.icon = max(l.icon, ansi.StringWidth(style.Icon+"  "))
	}
	l.extWidth = common.SuffixColumnWidth(l.extWidth)
	m.layout = l
	return l
}

// visibleSuffixLayout returns the widest suffix and the widest name without suffix
func (m *Model) visibleSuffixLayout() (int, int) {
	l := m.layoutOfNames()
	return l.extWidth, l.stemWidth
}

// displayColumns returns the columns to draw. With a property column, the name column is only as wide
// as the visible names need, so that the property stays close to them. The room that is left goes to a spacer.
func (m *Model) displayColumns() []columnDefinition {
	propIdx := slices.IndexFunc(m.columns, func(c columnDefinition) bool { return c.isProperty })
	if propIdx < 2 || m.Empty() {
		return m.columns
	}
	needed := m.visibleNameWidth()
	freed := m.columns[0].Size - needed
	if freed <= 0 {
		return m.columns
	}
	name := m.columns[0]
	name.Size = needed
	// The property goes right after the name, the other columns stay at the end of the row
	cols := []columnDefinition{name, m.columns[propIdx-1], m.columns[propIdx]}
	cols = append(cols, columnDefinition{columnRender: m.renderSpacer, Size: freed})
	return append(cols, m.columns[1:propIdx-1]...)
}

func (m *Model) renderSpacer(indexElement int, columnWidth int) string {
	return common.FilePanelItemRender(
		"",
		columnWidth,
		false,
		m.rowBG(indexElement),
		lipgloss.Left,
	)
}

// visibleNameWidth returns the width the name column needs to show the longest name
func (m *Model) visibleNameWidth() int {
	l := m.layoutOfNames()
	prefix := ansi.StringWidth(emptyCursor+" ") + ansi.StringWidth(m.renderSelectBox(false)) + gitMarkWidth(m)
	return prefix + l.icon + l.extWidth + l.stemWidth + 1
}
