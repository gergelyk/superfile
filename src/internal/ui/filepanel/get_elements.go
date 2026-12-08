package filepanel

import (
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/yorukot/superfile/src/internal/archive"
	"github.com/yorukot/superfile/src/internal/common"
	"github.com/yorukot/superfile/src/internal/remote"
	"github.com/yorukot/superfile/src/pkg/utils"
)

// readDir lists a local directory, an archive or a remote directory
func readDir(p string) ([]os.DirEntry, error) {
	if remote.IsPath(p) {
		return remote.ReadDirCached(p)
	}
	return archive.ReadDir(p)
}

// TODO : Take common.Config.CaseSensitiveSort as a function parameter
// and also consider testing this caseSensitive with both true and false in
// our unit_test TestReturnDirElement
// getDirectoryElements returns the directory elements for the panel's current location
func (m *Model) getDirectoryElements(displayDotFile bool) []Element {
	dirEntries, err := readDir(m.Location)
	if err != nil {
		slog.Error("Error while returning folder elements", "error", err)
		return nil
	}

	dirEntries = slices.DeleteFunc(dirEntries, func(e os.DirEntry) bool {
		// Entries not needed to be considered
		_, err := e.Info()
		return err != nil || (strings.HasPrefix(e.Name(), ".") && !displayDotFile)
	})
	dirEntries, ignored := m.applyGitIgnore(m.applyFilter(dirEntries))

	elements := sortFileElement(m.SortKind, m.SortReversed, dirEntries, m.Location)
	markIgnored(elements, ignored)
	return m.withParentElement(elements)
}

// withParentElement prepends the ".." item when enabled. Its location ends with "/..", so
// destructive operations on it fail instead of touching the parent directory.
func (m *Model) withParentElement(elements []Element) []Element {
	if !common.Config.ShowParentDirItem || remote.IsPath(m.Location) || archive.IsLocation(m.Location) ||
		filepath.Dir(m.Location) == m.Location {
		return elements
	}
	info, err := os.Stat(m.Location + "/" + parentElementName)
	if err != nil {
		return elements
	}
	parent := Element{
		Name:      parentElementName,
		Location:  m.Location + "/" + parentElementName,
		Directory: true,
		Info:      info,
	}
	return append([]Element{parent}, elements...)
}

// getDirectoryElementsBySearch returns filtered directory elements based on search string
func (m *Model) getDirectoryElementsBySearch(displayDotFile bool) []Element {
	searchString := m.SearchBar.Value()
	items, err := readDir(m.Location)
	if err != nil {
		slog.Error("Error while return folder element function", "error", err)
		return nil
	}

	folderElementMap := map[string]os.DirEntry{}
	fileAndDirectories := []string{}

	items, ignored := m.applyGitIgnore(m.applyFilter(items))
	for _, item := range items {
		fileInfo, err := item.Info()
		if err != nil {
			continue
		}
		if !displayDotFile && strings.HasPrefix(fileInfo.Name(), ".") {
			continue
		}

		fileAndDirectories = append(fileAndDirectories, item.Name())
		folderElementMap[item.Name()] = item
	}
	if len(fileAndDirectories) == 0 {
		return nil
	}
	// https://github.com/reinhrst/fzf-lib/blob/main/core.go#L43
	// fzf returns matches ordered by score; we subsequently sort by the chosen sort option.
	fzfResults := utils.FzfSearch(searchString, fileAndDirectories)
	dirElements := make([]os.DirEntry, 0, len(fzfResults))
	for _, item := range fzfResults {
		resultItem := folderElementMap[item.Key]
		dirElements = append(dirElements, resultItem)
	}

	elements := sortFileElement(m.SortKind, m.SortReversed, dirElements, m.Location)
	markIgnored(elements, ignored)
	return elements
}

// Helper to decide whether to skip updating a panel this tick.
func (m *Model) shouldSkipPanelUpdate(nowTime time.Time) bool {
	if remote.IsPath(m.Location) && !m.NeedsReRender() {
		// Re-read remote directories when the cached copy gets old
		return nowTime.Sub(m.LastTimeGetElement) < max(remote.CacheTTL(), remoteMinReRenderTime)
	}
	if !m.IsFocused {
		return nowTime.Sub(m.LastTimeGetElement) < nonFocussedPanelReRenderTime
	}

	reRenderTime := int(float64(m.ElemCount()) / ReRenderChunkDivisor)
	reRenderTime = min(reRenderTime, ReRenderMaxDelay)
	return !m.NeedsReRender() &&
		nowTime.Sub(m.LastTimeGetElement) < time.Duration(reRenderTime)*time.Second
}

func (m *Model) UpdateElementsIfNeeded(force bool, displayDotFile bool) {
	nowTime := time.Now()
	m.DotFilesHidden = !displayDotFile
	if force || !m.shouldSkipPanelUpdate(nowTime) {
		// Load elements for this panel (with/without search filter)
		anchor := m.captureAnchor()
		m.element = m.getElements(displayDotFile)
		m.restoreAnchor(anchor)
		// While searching, the columns keep the widths of the whole directory
		if m.SearchBar.Value() == "" || m.layout.location != m.Location {
			m.layout.valid = false
		}
		// Update file panel list
		m.LastTimeGetElement = nowTime

		// For hover to file on first time loading
		if m.TargetFile != "" {
			m.applyTargetFileCursor()
		}

		// If cursor becomes invalid due to element update, reset
		if m.ValidateCursorAndRenderIndex() != nil {
			m.scrollToCursor(0)
		}
		if m.refreshing && !m.reloading() {
			m.refreshing = false
			m.TargetFile = ""
		}
	}
}

// Retrieves elements for a panel based on search bar value and sort options.
func (m *Model) getElements(displayDotFile bool) []Element {
	if m.SearchBar.Value() != "" {
		return m.getDirectoryElementsBySearch(displayDotFile)
	}
	return m.getDirectoryElements(displayDotFile)
}
