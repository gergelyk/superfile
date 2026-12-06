package sidebar

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"

	"github.com/yorukot/superfile/src/internal/remote"

	"github.com/yorukot/superfile/src/pkg/utils"
)

type PinnedManager struct {
	filePath string
}

func NewPinnedFileManager(filePath string) PinnedManager {
	if err := utils.InitJSONFile(filePath); err != nil {
		slog.Error("Error initializing pinned JSON file", "error", err)
	}

	return PinnedManager{
		filePath: filePath,
	}
}

// Load reads the pinned directories from file and cleans non-existing ones
func (mgr *PinnedManager) Load() []directory {
	directories := []directory{}

	jsonData, err := os.ReadFile(mgr.filePath)
	if err != nil {
		slog.Error("Error reading pinned directories file", "error", err)
		return directories
	}

	// Check for the old format has been dropped in this manager
	if err := json.Unmarshal(jsonData, &directories); err != nil {
		slog.Error("Error parsing pinned directories data", "error", err)
		return directories
	}

	// Clean non-existing directories
	cleanedDirs := mgr.Clean(directories)

	return cleanedDirs
}

// Save marshals and writes the pinned directories to file.
func (mgr *PinnedManager) Save(dirs []directory) error {
	data, err := json.Marshal(dirs)
	if err != nil {
		return fmt.Errorf("error marshaling pinned directories: %w", err)
	}

	if err := os.WriteFile(mgr.filePath, data, utils.ConfigFilePerm); err != nil {
		return fmt.Errorf("error writing pinned directories file: %w", err)
	}

	return nil
}

// Add pins a directory. It does nothing if the directory is already pinned.
func (mgr *PinnedManager) Add(dir string, customName string) error {
	dirs := mgr.Load()
	if slices.ContainsFunc(dirs, func(d directory) bool { return d.Location == dir }) {
		return nil
	}
	name := filepath.Base(dir)
	if remote.IsPath(dir) {
		name = remote.Label(dir)
	}
	if customName != "" {
		name = customName
	}
	dirs = append(dirs, directory{
		Location: dir,
		Name:     name,
	})
	if err := mgr.Save(dirs); err != nil {
		return fmt.Errorf("error saving pinned directories: %w", err)
	}
	return nil
}

// Replace changes the location of the pinned entry with oldDir and oldName in place.
// If there is no such entry, it is added. It fails if newDir is pinned as another entry.
func (mgr *PinnedManager) Replace(oldDir, oldName, newDir string) error {
	dirs := mgr.Load()
	if oldDir != newDir && slices.ContainsFunc(dirs, func(d directory) bool { return d.Location == newDir }) {
		return errors.New("this location is already bookmarked")
	}
	if i := indexOf(dirs, oldDir, oldName); i >= 0 {
		dirs[i].Location = newDir
	} else {
		dirs = append(dirs, directory{Location: newDir, Name: remote.Label(newDir)})
	}
	if err := mgr.Save(dirs); err != nil {
		return fmt.Errorf("error saving pinned directories: %w", err)
	}
	return nil
}

func indexOf(dirs []directory, location, name string) int {
	return slices.IndexFunc(dirs, func(d directory) bool { return d.Location == location && d.Name == name })
}

// Duplicate inserts a copy of the entry right below it, named <name>-copy. The copy has the same location.
func (mgr *PinnedManager) Duplicate(location, name string) error {
	dirs := mgr.Load()
	i := indexOf(dirs, location, name)
	if i < 0 {
		return errors.New("bookmark not found")
	}
	copyName := name + "-copy"
	for n := 2; indexOf(dirs, location, copyName) >= 0; n++ {
		copyName = fmt.Sprintf("%s-copy%d", name, n)
	}
	dirs = slices.Insert(dirs, i+1, directory{Location: location, Name: copyName})
	if err := mgr.Save(dirs); err != nil {
		return fmt.Errorf("error saving pinned directories: %w", err)
	}
	return nil
}

// Remove unpins the entry with the location and the name. It does nothing if there is none.
func (mgr *PinnedManager) Remove(dir, name string) error {
	dirs := mgr.Load()
	if i := indexOf(dirs, dir, name); i >= 0 {
		dirs = slices.Delete(dirs, i, i+1)
	}
	if err := mgr.Save(dirs); err != nil {
		return fmt.Errorf("error saving pinned directories: %w", err)
	}
	return nil
}

// Clean removes non-existing directories and optionally saves the updated list
func (mgr *PinnedManager) Clean(dirs []directory) []directory {
	cleanedDirs := make([]directory, 0, len(dirs))
	for _, dir := range dirs {
		// Remote locations cannot be checked without connecting
		if remote.IsPath(dir.Location) {
			cleanedDirs = append(cleanedDirs, dir)
		} else if _, err := os.Stat(dir.Location); err == nil {
			cleanedDirs = append(cleanedDirs, dir)
		} else if !os.IsNotExist(err) {
			slog.Warn("error while checking pinned directory", "directory", dir.Location, "error", err)
		}
	}

	if len(cleanedDirs) == len(dirs) {
		return cleanedDirs
	}

	if err := mgr.Save(cleanedDirs); err != nil {
		slog.Error("error saving pinned directories", "error", err)
	}

	return cleanedDirs
}
