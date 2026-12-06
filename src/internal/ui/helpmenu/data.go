package helpmenu

import (
	"html"
	"path/filepath"
	"slices"
	"strings"

	"github.com/yorukot/superfile/src/internal/common"
	"github.com/yorukot/superfile/src/internal/ui/keyboardmap"
	"github.com/yorukot/superfile/src/pkg/utils"
)

// Return help menu for Hotkeys
func getData() []hotkeydata { //nolint: funlen,maintidx // This should be self contained
	data := []hotkeydata{
		{
			subTitle: "General",
		},
		{
			hotkey:         []string{"spf", ""},
			description:    "Open superfile",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.Confirm,
			description:    "Confirm / open",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.Quit,
			description:    "Quit",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.CdQuit,
			description:    "Quit and cd to the current directory; closes dialogs",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.ConfirmTyping,
			description:    "Confirm typing",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.CancelTyping,
			description:    "Cancel typing",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.OpenHelpMenu,
			description:    "Open this help",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.OpenSPFPrompt,
			description:    "Open SPF prompt",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.OpenZoxide,
			description:    "Open zoxide navigation",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.Refresh,
			description:    "Refresh panels (local and remote)",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.OpenKeyboardMap,
			description:    "Show the hotkeys on a keyboard (in a browser)",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.OpenRemote,
			description:    "Connect to an SSH host (new panel)",
			hotkeyWorkType: globalType,
		},
		{
			subTitle: "Panel navigation",
		},
		{
			hotkey:         common.Hotkeys.CreateNewFilePanel,
			description:    "Create new file panel",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.SplitFilePanel,
			description:    "New panel in the same directory",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.SyncPanelsToCurrentDir,
			description:    "Open the focused directory in all panels",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.OpenDirInLeftPanel,
			description:    "Open directory under cursor in the left panel",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.OpenDirInRightPanel,
			description:    "Open directory under cursor in the right panel",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.CloseFilePanel,
			description:    "Close panel",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.CloseOtherPanels,
			description:    "Close all panels except the first one",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.ToggleFilePreviewPanel,
			description:    "Toggle preview panel",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.OpenSortOptionsMenu,
			description:    "Open sort options menu",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.ToggleReverseSort,
			description:    "Toggle reverse sort",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.ToggleFooter,
			description:    "Toggle footer",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.ToggleTerminal,
			description:    "Toggle the built-in terminal",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.ToggleTerminalLarge,
			description:    "Toggle the built-in terminal, maximized",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.TerminalToFiles,
			description:    "Leave the built-in terminal open and go to the file panel (press again to return)",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.NextFilePanel,
			description:    "Next panel",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.PreviousFilePanel,
			description:    "Previous panel",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.FocusOnProcessBar,
			description:    "Focus process bar",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.FocusOnSidebar,
			description:    "Focus bookmarks (Tab returns)",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.FocusOnMetaData,
			description:    "Focus metadata",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.GitMenu,
			description:    "Git: top dir (t), log (l), branches (b/B), commit (c/C/a/A), push (p/P), pull (u), previous branch (z), discard (x/X)",
			hotkeyWorkType: normalType,
		},
		{
			hotkey:         common.Hotkeys.FocusOnClipboard,
			description:    "Focus clipboard (c: copied, x: cut)",
			hotkeyWorkType: globalType,
		},
		{
			subTitle: "Panel movement",
		},
		{
			hotkey:         common.Hotkeys.ListUp,
			description:    "Up",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.ListDown,
			description:    "Down",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.ListJumpUp,
			description:    "Jump up several items",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.ListJumpDown,
			description:    "Jump down several items",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.PageUp,
			description:    "Page up",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.PageDown,
			description:    "Page down",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.ParentDirectory,
			description:    "Parent directory",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.HomeDirectory,
			description:    "Home directory, root, then the start directory",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.FilePanelSelectAllItem,
			description:    "Select all",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.FilePanelToggleSelectItem,
			description:    "Toggle select",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.FilePanelToggleSelectItemNext,
			description:    "Toggle select and move down",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.FilePanelSelectModeItemsSelectUp,
			description:    "Select upwards",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.FilePanelSelectModeItemsSelectDown,
			description:    "Select downwards",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.ToggleDotFile,
			description:    "Show/hide dotfiles",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.CreateSymlink,
			description:    "Symlink clipboard item here",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.ToggleSuffixes,
			description:    "Cycle suffix display",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.SearchBar,
			description:    "Search",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.PinnedDirectory,
			description:    "Bookmark the current location",
			hotkeyWorkType: globalType,
		},
		{
			subTitle: "File operations",
		},
		{
			hotkey:         common.Hotkeys.FilePanelItemCreate,
			description:    "New file (end with " + string(filepath.Separator) + " for a folder)",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.FilePanelDirCreate,
			description:    "New folder",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.FilePanelItemRename,
			description:    "Rename (bulk rename in an editor if several are selected)",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.FilePanelItemRenameCase,
			description:    "Rename with preview: change case or regex",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.CopyItems,
			description:    "Copy",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.AddToClipboard,
			description:    "Add to clipboard",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.RemoveFromClipboard,
			description:    "Remove from clipboard (clipboard pane)",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.CutItems,
			description:    "Cut",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         []string{"1-9, 0"},
			description:    "Go to panel N (0 is the tenth panel)",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         []string{"shift+1-9, 0"},
			description:    "Move or copy to panel N (m moves, c copies, q or Esc cancels)",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.CopyToNextPanel,
			description:    "Copy to next panel",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.MoveToNextPanel,
			description:    "Move to next panel",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.PasteItems,
			description:    "Paste",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.DeleteItems,
			description:    "Delete (trash)",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.PermanentlyDeleteItems,
			description:    "Delete permanently",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.CopyPath,
			description:    "Copy selected paths or current directory path",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.ExtractFile,
			description:    "Extract archive",
			hotkeyWorkType: normalType,
		},
		{
			hotkey:         common.Hotkeys.BackupItem,
			description:    "Back up a file or directory (.bXY), or restore a backup",
			hotkeyWorkType: normalType,
		},
		{
			hotkey:         common.Hotkeys.CompressFile,
			description:    "Create archive (zip, tar, tgz, 7z)",
			hotkeyWorkType: normalType,
		},
		{
			hotkey:         common.Hotkeys.OpenFileWithEditor,
			description:    "Open in default editor",
			hotkeyWorkType: normalType,
		},
		{
			hotkey:         common.Hotkeys.ServeHTML,
			description:    "Open the HTML file under the cursor in a viewer window, through a local web server",
			hotkeyWorkType: normalType,
		},
		{
			hotkey:         common.Hotkeys.ViewFile,
			description:    "View in a browser (also remote files up to 5 MiB)",
			hotkeyWorkType: normalType,
		},
		{
			hotkey:         common.Hotkeys.OpenWithEditor,
			description:    "Open with an external editor",
			hotkeyWorkType: normalType,
		},
		{
			hotkey:         common.Hotkeys.ChooseColumnProperty,
			description:    "Show a property of the items in a column",
			hotkeyWorkType: normalType,
		},
		{
			hotkey:         common.Hotkeys.GenerateProducts,
			description:    "Generate a .md5 file or GPG signatures (.asc) of the selected files",
			hotkeyWorkType: normalType,
		},
		{
			hotkey:         common.Hotkeys.GenerateThumbnails,
			description:    "Generate thumbnails (.thumbs) of the selected images, or of all images in the directory if none are selected",
			hotkeyWorkType: normalType,
		},
		{
			hotkey:         common.Hotkeys.OpenDocker,
			description:    "Browse the files of a running Docker container",
			hotkeyWorkType: normalType,
		},
		{
			hotkey:         common.Hotkeys.RestoreTrash,
			description:    "Restore files from the trash (needs gio)",
			hotkeyWorkType: normalType,
		},
		{
			hotkey:         common.Hotkeys.ShowExif,
			description:    "Show EXIF data of a JPEG image",
			hotkeyWorkType: normalType,
		},
		{
			hotkey:         common.Hotkeys.DiffFiles,
			description:    "Compare 2 or 3 selected files or directories (in one or several panels) with the diff tool",
			hotkeyWorkType: normalType,
		},
		{
			hotkey:         common.Hotkeys.DiffFilesTerminal,
			description:    "Compare 2 selected files in the terminal (difftastic if installed, otherwise diff)",
			hotkeyWorkType: normalType,
		},
		{
			hotkey:         common.Hotkeys.FilterPanel,
			description:    "Show only the files matching glob patterns separated by | (directories always stay)",
			hotkeyWorkType: normalType,
		},
		{
			hotkey:         common.Hotkeys.ToggleGitIgnored,
			description:    "Switch the items ignored by git (.gitignore) in the focused panel between visible, dimmed and hidden",
			hotkeyWorkType: normalType,
		},
		{
			hotkey:         common.Hotkeys.ClearFilter,
			description:    "Remove the filter of the focused panel",
			hotkeyWorkType: normalType,
		},
		{
			hotkey:         common.Hotkeys.VerifyFile,
			description:    "Verify the GPG signature (.asc) or the checksums (.md5) under the cursor",
			hotkeyWorkType: normalType,
		},
		{
			hotkey:         common.Hotkeys.OpenCurrentDirectoryWithEditor,
			description:    "Open current directory in editor",
			hotkeyWorkType: normalType,
		},
		{
			subTitle: "Bookmarks pane (only these keys work while it is focused)",
		},
		{
			hotkey:         []string{"a-z, 1-9", ""},
			description:    "Open the bookmark with that shortcut (shown on its row)",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         []string{"K", "J"},
			description:    "Jump up / down several items",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         []string{"tab", "esc"},
			description:    "Return to the file panels",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.PageUp,
			description:    "Jump to the top of the previous section",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.PageDown,
			description:    "Jump to the top of the next section",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.PinnedDirectory,
			description:    "Bookmark current location (from a file panel; asks for a name)",
			hotkeyWorkType: globalType,
		},
		{
			hotkey:         common.Hotkeys.DeleteItems,
			description:    "Remove bookmark (asks to confirm)",
			hotkeyWorkType: globalType,
		},
	}

	return data
}

// bookmarksSection is the title of the first section that is not about the file panels
const bookmarksSection = "Bookmarks pane"

// Bindings returns the hotkeys of the file panels with their descriptions
func Bindings() []keyboardmap.Binding {
	var result []keyboardmap.Binding
	for _, d := range getData() {
		if strings.HasPrefix(d.subTitle, bookmarksSection) {
			break
		}
		if d.subTitle == "" && d.description != "" && !slices.Contains(d.hotkey, "spf") {
			result = append(result, keyboardmap.Binding{Keys: d.hotkey, Description: d.description})
		}
	}
	return result
}

// Table returns all the hotkeys, grouped in sections, as an HTML table
func Table() string {
	var sb strings.Builder
	sb.WriteString("<style>.ht{border-collapse:collapse;margin:24px auto;font-size:13px}" +
		".ht td,.ht th{padding:3px 12px;border-bottom:1px solid #30363d;text-align:left}" +
		".ht th{color:#58a6ff;padding-top:14px}.ht td:first-child{font-family:monospace;color:#c9d1d9}</style>" +
		"<table class=\"ht\">")
	for _, d := range getData() {
		if d.subTitle != "" {
			sb.WriteString("<tr><th colspan=\"2\">" + html.EscapeString(d.subTitle) + "</th></tr>")
			continue
		}
		var keys []string
		for _, k := range d.hotkey {
			if k != "" {
				keys = append(keys, html.EscapeString(k))
			}
		}
		sb.WriteString("<tr><td>" + strings.Join(keys, ", ") + "</td><td>" +
			html.EscapeString(d.description) + "</td></tr>")
	}
	sb.WriteString("</table>")
	return sb.String()
}

func removeOrphanSections(items []hotkeydata) []hotkeydata {
	var result []hotkeydata
	// Since we can't know beforehand which section are we actually filtering
	// we may end up in a scenario where there are two sections (General, Panel navigation)
	// with no hotkeys between them, so we need to remove the section which its hotkeys was
	// completely filtered out (Orphan sections)
	for i := range items {
		if items[i].subTitle != "" {
			// Look ahead: is the next item a real hotkey?
			if i+1 < len(items) && items[i+1].subTitle == "" {
				result = append(result, items[i])
			}
			// Else: skip this subtitle because no children
		} else {
			result = append(result, items[i])
		}
	}
	return result
}

func (m *Model) filter(query string) {
	filtered := fuzzySearch(query, m.data)
	filtered = removeOrphanSections(filtered)

	m.filteredData = filtered
	if len(filtered) == 0 {
		m.cursor = 0
	} else {
		m.cursor = 1
	}
	m.renderIndex = 0
}

// Fuzzy search function for a list of helpMenuModalData.
// inspired from: sidebar/directory_utils.go
func fuzzySearch(query string, data []hotkeydata) []hotkeydata {
	if len(data) == 0 {
		return []hotkeydata{}
	}

	// Optimization - This haystack can be kept precomputed based on description
	// instead of re computing it in each call
	haystack := []string{}
	idxMap := []int{}
	for i, item := range data {
		if item.subTitle != "" {
			continue
		}
		searchText := strings.Join(item.hotkey, " ") + " " + item.description
		haystack = append(haystack, searchText)
		idxMap = append(idxMap, i)
	}

	matchedIdx := map[int]struct{}{}
	for _, match := range utils.FzfSearch(query, haystack) {
		matchedIdx[idxMap[match.HayIndex]] = struct{}{}
	}

	results := []hotkeydata{}
	for i, d := range data {
		_, isMatch := matchedIdx[i]
		if d.subTitle != "" || isMatch {
			results = append(results, d)
		}
	}

	return results
}
