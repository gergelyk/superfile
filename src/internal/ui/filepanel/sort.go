package filepanel

import (
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/fvbommel/sortorder"

	"github.com/yorukot/superfile/src/internal/common"
	"github.com/yorukot/superfile/src/internal/remote"
	"github.com/yorukot/superfile/src/internal/ui/metadata"
	"github.com/yorukot/superfile/src/internal/ui/sortmodel"
)

func getOrderingFunc(elements []Element, reversed bool, sortKind sortmodel.SortKind) sliceOrderFunc {
	var order func(i, j int) bool
	switch sortKind {
	case sortmodel.SortByName:
		order = func(i, j int) bool {
			// One of them is a directory, and other is not
			if elements[i].Directory != elements[j].Directory {
				return elements[i].Directory
			}
			if common.Config.CaseSensitiveSort {
				return elements[i].Name < elements[j].Name != reversed
			}
			return strings.ToLower(elements[i].Name) < strings.ToLower(elements[j].Name) != reversed
		}
	case sortmodel.SortBySize:
		order = getSizeOrderingFunc(elements, reversed)
	case sortmodel.SortByDate:
		order = filesAfterDirs(elements, func(i, j int) bool {
			return elements[i].Info.ModTime().After(elements[j].Info.ModTime()) != reversed
		})
	case sortmodel.SortBySizeDirs:
		order = getSizeWithDirsOrderingFunc(elements, reversed, false)
	case sortmodel.SortBySizeDisk:
		order = getSizeOnDiskOrderingFunc(elements, reversed)
	case sortmodel.SortBySizeDiskDirs:
		order = getSizeWithDirsOrderingFunc(elements, reversed, true)
	case sortmodel.SortByDateCreated:
		order = filesAfterDirs(elements, func(i, j int) bool {
			return creationTime(elements[i]).After(creationTime(elements[j])) != reversed
		})
	case sortmodel.SortByType:
		order = getTypeOrderingFunc(elements, reversed)
	case sortmodel.SortByNatural:
		order = func(i, j int) bool {
			// One of them is a directory, and other is not
			if elements[i].Directory != elements[j].Directory {
				return elements[i].Directory
			}
			if common.Config.CaseSensitiveSort {
				return sortorder.NaturalLess(elements[i].Name, elements[j].Name) != reversed
			}
			return sortorder.NaturalLess(
				strings.ToLower(elements[i].Name),
				strings.ToLower(elements[j].Name),
			) != reversed
		}
	}
	return order
}

// filesAfterDirs keeps directories before files, whatever the order of the rest is
// SizeProperty returns the column property that shows the sizes the sort kind orders by
func SizeProperty(kind sortmodel.SortKind) (string, bool) {
	switch kind { //nolint:exhaustive // the other kinds do not order by size
	case sortmodel.SortBySize:
		return metadata.SizeProperty(false, false), true
	case sortmodel.SortBySizeDirs:
		return metadata.SizeProperty(false, true), true
	case sortmodel.SortBySizeDisk:
		return metadata.SizeProperty(true, false), true
	case sortmodel.SortBySizeDiskDirs:
		return metadata.SizeProperty(true, true), true
	}
	return "", false
}

func filesAfterDirs(elements []Element, order sliceOrderFunc) sliceOrderFunc {
	return func(i, j int) bool {
		if elements[i].Directory != elements[j].Directory {
			return elements[i].Directory
		}
		return order(i, j)
	}
}

// getSizeOnDiskOrderingFunc sorts files by the space they use, directories by name
func getSizeOnDiskOrderingFunc(elements []Element, reversed bool) sliceOrderFunc {
	return func(i, j int) bool {
		if elements[i].Directory != elements[j].Directory {
			return elements[i].Directory
		}
		if elements[i].Directory {
			return strings.ToLower(elements[i].Name) < strings.ToLower(elements[j].Name) != reversed
		}
		return metadata.SizeOnDisk(elements[i].Info) < metadata.SizeOnDisk(elements[j].Info) != reversed
	}
}

// creationTime is the birth time of the element, or its modification time when the file system has none
func creationTime(e Element) time.Time {
	if remote.IsPath(e.Location) {
		return e.Info.ModTime()
	}
	return metadata.CreationTime(e.Location, e.Info)
}

func getSizeOrderingFunc(elements []Element, reversed bool) sliceOrderFunc {
	return func(i, j int) bool {
		// Directories at the top sorted by direct child count (not recursive)
		// Files sorted by size

		// One of them is a directory, and other is not
		if elements[i].Directory != elements[j].Directory {
			return elements[i].Directory
		}

		// This needs to be improved, and we should sort by actual size only
		// Repeated recursive read would be slow, so we could cache
		if elements[i].Directory && elements[j].Directory {
			// Counting the children would need a request per directory
			if remote.IsPath(elements[i].Location) {
				return elements[i].Name < elements[j].Name != reversed
			}
			filesI, err := readDir(elements[i].Location)
			// No need of early return, we only call len() on filesI, so nil would
			// just result in 0
			if err != nil {
				slog.Error("Error when reading directory during sort", "error", err)
			}
			filesJ, err := readDir(elements[j].Location)
			if err != nil {
				slog.Error("Error when reading directory during sort", "error", err)
			}
			return len(filesI) < len(filesJ) != reversed
		}
		return elements[i].Info.Size() < elements[j].Info.Size() != reversed
	}
}

func getTypeOrderingFunc(elements []Element, reversed bool) sliceOrderFunc {
	return func(i, j int) bool {
		// One of them is a directory, and the other is not
		if elements[i].Directory != elements[j].Directory {
			return elements[i].Directory
		}

		var extI, extJ string
		if !elements[i].Directory {
			extI = strings.ToLower(filepath.Ext(elements[i].Name))
		}
		if !elements[j].Directory {
			extJ = strings.ToLower(filepath.Ext(elements[j].Name))
		}

		// Compare by extension/type
		if extI != extJ {
			return (extI < extJ) != reversed
		}

		// If same type, fall back to name
		if common.Config.CaseSensitiveSort {
			return (elements[i].Name < elements[j].Name) != reversed
		}
		return (strings.ToLower(elements[i].Name) < strings.ToLower(elements[j].Name)) != reversed
	}
}

func sortFileElement(sortKind sortmodel.SortKind, reversed bool, dirEntries []os.DirEntry, location string) []Element {
	elements := make([]Element, 0, len(dirEntries))
	for _, item := range dirEntries {
		info, err := item.Info()
		if err != nil {
			slog.Error("Error while retrieving file info during sort",
				"error", err, "path", filepath.Join(location, item.Name()))
			continue
		}

		elements = append(elements, Element{
			Name:      item.Name(),
			Directory: item.IsDir() || isSymlinkToDir(location, info, item.Name()),
			Location:  filepath.Join(location, item.Name()),
			Info:      info,
		})
	}

	sort.Slice(elements, getOrderingFunc(elements, reversed, sortKind))

	return elements
}

// Symlinks to directories are to be identified as directories
func isSymlinkToDir(location string, info os.FileInfo, name string) bool {
	if info.Mode()&os.ModeSymlink != 0 {
		target := filepath.Join(location, name)
		stat := os.Stat
		if remote.IsPath(target) {
			stat = remote.StatCached
		}
		targetInfo, errStat := stat(target)
		return errStat == nil && targetInfo.IsDir()
	}
	return false
}

func (m *Model) getPageScrollSize() int {
	scrollSize := common.Config.PageScrollSize
	if scrollSize <= 0 {
		// Use default full page behavior
		scrollSize = m.PanelElementHeight()
	}
	return scrollSize
}
