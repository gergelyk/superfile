//go:build darwin || freebsd

package metadata

import (
	"os"
	"syscall"
	"time"
)

// getCreationTime returns the birth time of the file
func getCreationTime(_ string, info os.FileInfo) (time.Time, bool) {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return time.Time{}, false
	}
	return time.Unix(
		int64(stat.Birthtimespec.Sec),
		int64(stat.Birthtimespec.Nsec),
	), true //nolint:unconvert // types differ
}
