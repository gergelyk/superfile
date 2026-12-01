package filepanel

import (
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/yorukot/superfile/src/internal/remote"
	"github.com/yorukot/superfile/src/internal/ui/metadata"
)

const (
	dirSizeTTL      = 30 * time.Second
	dirSizeWorkers  = 4
	dirSizeNotKnown = int64(0)
)

type dirSizeEntry struct {
	apparent int64
	disk     int64
	at       time.Time
}

// The sizes of directories are counted in the background, the sort uses what is known
//
//nolint:gochecknoglobals // shared app state
var (
	dirSizeMu       sync.Mutex
	dirSizes        = map[string]dirSizeEntry{}
	dirSizeInflight = map[string]bool{}
	dirSizeVersion  atomic.Uint64
	dirSizeSlots    = make(chan struct{}, dirSizeWorkers)
)

// DirSizeVersion changes whenever a directory size was counted
func DirSizeVersion() uint64 {
	return dirSizeVersion.Load()
}

// DirSizesBusy tells whether directory sizes are being counted
func DirSizesBusy() bool {
	dirSizeMu.Lock()
	defer dirSizeMu.Unlock()
	return len(dirSizeInflight) > 0
}

// dirSize returns the last known size of the directory with everything in it, and starts counting again
// when it is unknown or old
func dirSize(path string, onDisk bool) int64 {
	dirSizeMu.Lock()
	defer dirSizeMu.Unlock()
	e, known := dirSizes[path]
	if (!known || time.Since(e.at) > dirSizeTTL) && !dirSizeInflight[path] {
		dirSizeInflight[path] = true
		go func() {
			dirSizeSlots <- struct{}{}
			usage := metadata.DiskUsage([]string{path})
			<-dirSizeSlots
			dirSizeMu.Lock()
			dirSizes[path] = dirSizeEntry{apparent: usage.Apparent, disk: usage.Disk, at: time.Now()}
			delete(dirSizeInflight, path)
			dirSizeMu.Unlock()
			dirSizeVersion.Add(1)
		}()
	}
	if !known {
		return dirSizeNotKnown
	}
	if onDisk {
		return e.disk
	}
	return e.apparent
}

// getSizeWithDirsOrderingFunc sorts by size, directories with their content. Directories stay before files.
func getSizeWithDirsOrderingFunc(elements []Element, reversed, onDisk bool) sliceOrderFunc {
	sizes := make([]int64, len(elements))
	for i, e := range elements {
		sizes[i] = e.Info.Size()
		if onDisk {
			sizes[i] = metadata.SizeOnDisk(e.Info)
		}
		if e.Directory && !remote.IsPath(e.Location) {
			sizes[i] = dirSize(e.Location, onDisk)
		}
	}
	// The order has to follow the elements while they are swapped by the sort
	byName := map[string]int64{}
	for i, e := range elements {
		byName[e.Name] = sizes[i]
	}
	return func(i, j int) bool {
		if elements[i].Directory != elements[j].Directory {
			return elements[i].Directory
		}
		si, sj := byName[elements[i].Name], byName[elements[j].Name]
		if si != sj {
			return (si < sj) != reversed
		}
		return strings.ToLower(elements[i].Name) < strings.ToLower(elements[j].Name)
	}
}
