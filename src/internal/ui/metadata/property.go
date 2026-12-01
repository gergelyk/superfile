package metadata

import (
	"os"
	"strings"
	"sync"
	"time"

	"github.com/yorukot/superfile/src/internal/common"
	"github.com/yorukot/superfile/src/internal/remote"
)

const (
	// Number of properties that are computed at the same time
	propertyWorkers = 4
	// Number of values that are kept
	propertyMaxItems = 5000
	// Format of the dates in the file panel column
	propertyDateFormat = "2006-01-02 15:04"
)

// SizeProperty returns the name of the size property for the given way of counting
func SizeProperty(onDisk, withDirs bool) string {
	switch {
	case onDisk && withDirs:
		return propDiskSizeAll
	case onDisk:
		return propDiskSize
	case withDirs:
		return propActualSizeAll
	}
	return propActualSize
}

// Properties returns the names of the properties that can be shown in a file panel column.
// Name and the size of the selection are not included, as they make no sense there.
func Properties() []string {
	props := []string{
		propActualSize,
		propActualSizeAll,
		propDiskSize,
		propDiskSizeAll,
		keyFileType,
		keyPermissions,
		keyAttributes,
		keyDataModified,
		keyDateCreated,
		keyOwnerGroup,
	}
	if common.Config.EnableMD5Checksum {
		props = append(props, keyMd5Checksum)
	}
	return props
}

type propertyKey struct {
	path    string
	prop    string
	modTime time.Time
}

var (
	propertyMu      sync.Mutex                             //nolint:gochecknoglobals // shared cache
	propertyValues  = map[propertyKey]string{}             //nolint:gochecknoglobals // shared cache
	propertyPending = map[propertyKey]bool{}               //nolint:gochecknoglobals // shared cache
	propertyNotify  func()                                 //nolint:gochecknoglobals // set once at start
	propertyLimiter = make(chan struct{}, propertyWorkers) //nolint:gochecknoglobals // shared limiter
)

// SetPropertyNotifier sets the function called when a property that was being computed is ready
func SetPropertyNotifier(fn func()) {
	propertyMu.Lock()
	propertyNotify = fn
	propertyMu.Unlock()
}

// PropertyValue returns the value of the property for a file panel column. Cheap values come
// immediately. The others are computed in the background and shown as "..." until they are ready,
// when the notifier is called.
func PropertyValue(path string, info os.FileInfo, prop string) string {
	if info == nil {
		return ""
	}
	if remote.IsPath(path) {
		return remoteProperty(info, prop)
	}
	switch prop {
	case keyPermissions:
		return formatPermissions(info.Mode())
	case keyDataModified:
		return info.ModTime().Format(propertyDateFormat)
	case keySize, propActualSize:
		if info.IsDir() {
			return ""
		}
		return common.FormatFileSizeAligned(info.Size())
	case propDiskSize:
		if info.IsDir() {
			return ""
		}
		return common.FormatFileSizeAligned(getSizeOnDisk(info))
	case propActualSizeAll, propDiskSizeAll:
		if !info.IsDir() {
			return sizeOf(info, prop == propDiskSizeAll)
		}
	}

	key := propertyKey{path, prop, info.ModTime()}
	propertyMu.Lock()
	defer propertyMu.Unlock()
	if v, ok := propertyValues[key]; ok {
		return v
	}
	if !propertyPending[key] {
		propertyPending[key] = true
		go computeProperty(key, info)
	}
	return "..."
}

func remoteProperty(info os.FileInfo, prop string) string {
	switch prop {
	case keyPermissions:
		return formatPermissions(info.Mode())
	case keyDataModified:
		return info.ModTime().Format(propertyDateFormat)
	case keySize, propActualSize, propActualSizeAll:
		if info.IsDir() {
			return ""
		}
		return common.FormatFileSizeAligned(info.Size())
	case keyFileType:
		return simpleFileType(info)
	}
	return ""
}

func computeProperty(key propertyKey, info os.FileInfo) {
	propertyLimiter <- struct{}{}
	value := slowProperty(key.path, key.prop, info)
	<-propertyLimiter

	propertyMu.Lock()
	if len(propertyValues) >= propertyMaxItems {
		clear(propertyValues)
	}
	propertyValues[key] = value
	delete(propertyPending, key)
	notify := propertyNotify
	propertyMu.Unlock()
	if notify != nil {
		notify()
	}
}

// slowProperty computes values that need to touch the file system or run commands
func slowProperty(path, prop string, info os.FileInfo) string {
	isLink := info.Mode()&os.ModeSymlink != 0
	var value string
	var ok bool
	switch prop {
	case keyFileType:
		if isLink {
			return "Symbolic link"
		}
		value, ok = getFileType(path)
		value = firstFileTypePart(value)
	case keyAttributes:
		if info.Mode().IsRegular() || info.IsDir() {
			value, ok = getFileAttributes(path)
		}
	case keyDateCreated:
		var t time.Time
		if t, ok = getCreationTime(path, info); ok {
			value = t.Format(propertyDateFormat)
		}
	case keyOwnerGroup:
		owner, group := getOwnerAndGroup(info)
		value, ok = owner+" / "+group, owner != "" || group != ""
	case propActualSizeAll, propDiskSizeAll:
		usage := DiskUsage([]string{path})
		value, ok = common.FormatFileSizeAligned(usage.Apparent), true
		if prop == propDiskSizeAll {
			value = common.FormatFileSizeAligned(usage.Disk)
		}
	case keySymlink:
		if isLink {
			target, err := os.Readlink(path)
			value, ok = target, err == nil
		}
	case keyArchitecture:
		if info.Mode().IsRegular() {
			arch, err := GetBinaryArchitecture(path)
			value, ok = arch, err == nil
		}
	case keyMd5Checksum:
		if info.Mode().IsRegular() {
			sum, err := calculateMD5Checksum(path)
			value, ok = sum, err == nil
		}
	}
	if !ok {
		return ""
	}
	return value
}

func sizeOf(info os.FileInfo, onDisk bool) string {
	if onDisk {
		return common.FormatFileSizeAligned(getSizeOnDisk(info))
	}
	return common.FormatFileSizeAligned(info.Size())
}

// firstFileTypePart keeps what comes before the first comma of the file type, and adds an ellipsis if there is more
func firstFileTypePart(fileType string) string {
	first, rest, found := strings.Cut(fileType, ",")
	if !found || strings.TrimSpace(rest) == "" {
		return strings.TrimSpace(first)
	}
	return strings.TrimSpace(first) + "..."
}
