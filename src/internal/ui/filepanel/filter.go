package filepanel

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// ParseFilter splits the filter into glob patterns separated by |. Empty patterns are dropped.
func ParseFilter(filter string) ([]string, error) {
	var patterns []string
	for _, p := range strings.Split(filter, "|") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if _, err := filepath.Match(p, ""); err != nil {
			return nil, errors.New("Invalid pattern: " + p)
		}
		patterns = append(patterns, strings.ToLower(p))
	}
	return patterns, nil
}

// SetFilter sets the filter of the panel, an empty one removes it. The caller updates the elements.
func (m *Model) SetFilter(filter string) {
	m.Filter = strings.TrimSpace(filter)
}

// applyFilter drops the files that match none of the patterns of the filter. Directories always stay.
func (m *Model) applyFilter(entries []os.DirEntry) []os.DirEntry {
	patterns, err := ParseFilter(m.Filter)
	if err != nil || len(patterns) == 0 {
		return entries
	}
	return slices.DeleteFunc(entries, func(e os.DirEntry) bool {
		info, infoErr := e.Info()
		if infoErr != nil || e.IsDir() || isSymlinkToDir(m.Location, info, e.Name()) {
			return false
		}
		name := strings.ToLower(e.Name())
		return !slices.ContainsFunc(patterns, func(p string) bool {
			ok, _ := filepath.Match(p, name)
			return ok
		})
	})
}
