package internal

import (
	"cmp"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/yorukot/superfile/src/internal/archive"
	"github.com/yorukot/superfile/src/internal/common"
	"github.com/yorukot/superfile/src/internal/remote"
	"github.com/yorukot/superfile/src/internal/ui/filepanel"
)

// copyPathChoiceKey handles the keys of the dialog that asks which form of the paths to copy
func (m *model) copyPathChoiceKey(msg string) tea.Cmd {
	form := ""
	switch {
	case msg == "a":
		form = "absolute"
	case msg == "n":
		form = "names"
	case msg == "f":
		form = "full"
	case msg == "r" && m.notifyModel.InArchive():
		form = "relative"
	case msg == "g" && m.pathsInGitRepo(m.pathsToCopy(m.getFocusedFilePanel())):
		form = "git"
	case isCancelKey(msg):
		m.notifyModel.Close()
	}
	if form == "" {
		return nil
	}
	m.notifyModel.Close()
	text := copiedPathsText(m.pathsToCopy(m.getFocusedFilePanel()), form)
	if err := m.writeClipboard(text); err != nil {
		slog.Error("Error while copy path", "error", err)
	}
	return nil
}

// pathsToCopy returns the selected items, or the current directory if nothing is selected
func (m *model) pathsToCopy(panel *filepanel.Model) []string {
	if panel.SelectedCount() > 0 {
		return panel.GetSelectedLocationsSortedAsVisible()
	}
	return []string{panel.Location}
}

// copiedPathsText formats the paths as absolute paths, names, or paths relative to the directory that
// contains .git. Paths outside of a git repository stay absolute.
func copiedPathsText(paths []string, form string) string {
	lines := make([]string, len(paths))
	for i, p := range paths {
		switch {
		case form == "full":
			lines[i] = fullName(remote.Label(p))
		case form == "names":
			lines[i] = nameWithoutSuffix(p)
		case form == "relative":
			lines[i] = archiveRelative(p)
		case form == "git" && !remote.IsPath(p):
			lines[i] = gitRelativePath(p)
		default:
			lines[i] = archive.URI(remote.Label(p))
		}
	}
	return strings.Join(lines, "\n")
}

// archiveRelative is the path relative to the top of the archive, a path outside archives stays as it is
func archiveRelative(p string) string {
	if _, inner, ok := archive.Split(p); ok {
		return cmp.Or(inner, ".")
	}
	return remote.Label(p)
}

// fullName is the file name, for a table or view it is preceded by the name of the database file
func fullName(p string) string {
	if arch, inner, ok := archive.Split(p); ok && inner != "" && archive.KindOf(arch) == archive.KindSQLite {
		return filepath.Base(arch) + "/" + inner
	}
	return filepath.Base(p)
}

// pathsInGitRepo reports whether any of the paths is inside a directory that contains .git
func (m *model) pathsInGitRepo(paths []string) bool {
	return slices.ContainsFunc(paths, func(p string) bool {
		return !remote.IsPath(p) && inGitRepo(p)
	})
}

func inGitRepo(p string) bool {
	return findGitRoot(p) != ""
}

func nameWithoutSuffix(p string) string {
	var mode os.FileMode
	if info, err := os.Lstat(p); err == nil {
		mode = info.Mode()
	}
	stem, _ := common.SplitSuffix(filepath.Base(remote.Label(p)), mode)
	return stem
}

func gitRelativePath(p string) string {
	for dir := filepath.Dir(p); ; dir = filepath.Dir(dir) {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			if rel, err := filepath.Rel(dir, p); err == nil {
				return rel
			}
			return p
		}
		if dir == filepath.Dir(dir) {
			return p
		}
	}
}
