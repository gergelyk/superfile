package sidebar

import (
	"log/slog"

	"github.com/yorukot/superfile/src/internal/ui"

	"github.com/charmbracelet/x/ansi"

	"github.com/yorukot/superfile/src/internal/common"
	"github.com/yorukot/superfile/src/internal/ui/rendering"
)

// Render returns the rendered sidebar string.
func (s *Model) Render(sidebarFocused bool, currentFilePanelLocation string) string {
	if s.Disabled() {
		return ""
	}

	r := ui.SidebarRenderer(s.height, s.width, sidebarFocused)

	// Narrow sidebars have no room for these
	if s.width >= minTitleSidebarWidth {
		r.SetBorderTitle(sidebarTitle)
	}
	if sidebarFocused && s.width >= minReturnHintSidebarWidth {
		r.SetBorderInfoItems(sidebarReturnHint)
	}

	if s.searchBar.Focused() || s.searchBar.Value() != "" || sidebarFocused {
		// Indented like the icons of the rows
		r.AddLines("  " + s.searchSel.View(s.searchBar))
	}

	if s.NoActualDir() {
		r.AddLines(common.SideBarNoneText)
	} else {
		s.directoriesRender(currentFilePanelLocation, sidebarFocused, r)
	}
	return r.Render()
}

// directoriesRender handles the iterative rendering of directories within the sidebar model.
func (s *Model) directoriesRender(curFilePanelFileLocation string, //nolint:gocognit // long but linear
	sideBarFocused bool, r *rendering.Renderer) {
	// Cursor should always point to a valid directory at this point
	if s.isCursorInvalid() {
		slog.Error("Unexpected situation in sideBar Model. "+
			"Cursor is at invalid position, while there are valid directories", "cursor", s.cursor,
			"directory count", len(s.directories))
	}

	// TODO : This is not true when searchbar is not rendered(totalHeight is 2, not 3),
	// so we end up underutilizing one line for our render. But it wont break anything.
	totalHeight := sideBarInitialHeight
	mainPanelHeight := s.height - common.BorderPadding
	for i := s.renderIndex; i < len(s.directories); i++ {
		if totalHeight+s.directories[i].requiredHeight() > mainPanelHeight {
			break
		}

		totalHeight += s.directories[i].requiredHeight()

		switch s.directories[i] {
		case homeDividerDir:
			r.AddLines("", common.SideBarHomeDivider, "")
		case pinnedDividerDir:
			r.AddLines("", common.SideBarPinnedDivider, "")
		case remoteDividerDir:
			r.AddLines("", common.SideBarRemoteDivider, "")
		case diskDividerDir:
			r.AddLines("", common.SideBarDisksDivider, "")
		default:
			onCursor := s.cursor == i && sideBarFocused && !s.searchBar.Focused()
			if s.renaming && s.cursor == i {
				r.AddLines(s.renameSel.View(s.rename))
			} else {
				renderStyle := common.SidebarStyle
				if s.directories[i].Location == curFilePanelFileLocation {
					renderStyle = common.SidebarSelectedStyle
				}
				if onCursor {
					// Like in the file panel, the text stays the same and only the background is emphasized
					if bg := common.SidebarCursorRowBackground(); bg != nil {
						renderStyle = renderStyle.Background(bg)
						text := ansi.Truncate(
							shortcutPrefix(s.directories[i])+s.directories[i].Icon+" "+s.directories[i].Name,
							s.width-common.BorderPadding,
							"",
						)
						r.AddLines(renderStyle.Width(s.width - common.BorderPadding).Render(text))
						continue
					}
				}
				line := common.FilePanelCursorStyle.Render(shortcutPrefix(s.directories[i])) +
					renderStyle.Render(s.directories[i].Icon+" ") +
					renderStyle.Render(s.directories[i].Name)
				r.AddLineWithCustomTruncate(line, rendering.TailsTruncateRight)
			}
		}
	}
}

// shortcutPrefix is the two characters before an item. It shows the shortcut of a bookmark.
func shortcutPrefix(d directory) string {
	if d.Shortcut == "" {
		return "  "
	}
	return d.Shortcut + " "
}
