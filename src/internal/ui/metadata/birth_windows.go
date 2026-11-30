//go:build windows

package metadata

import (
	"os"
	"syscall"
	"time"
)

// getCreationTime returns the creation time of the file
func getCreationTime(_ string, info os.FileInfo) (time.Time, bool) {
	data, ok := info.Sys().(*syscall.Win32FileAttributeData)
	if !ok {
		return time.Time{}, false
	}
	return time.Unix(0, data.CreationTime.Nanoseconds()), true
}
