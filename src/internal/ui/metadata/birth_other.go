//go:build !linux && !darwin && !freebsd && !windows

package metadata

import (
	"os"
	"time"
)

func getCreationTime(_ string, _ os.FileInfo) (time.Time, bool) {
	return time.Time{}, false
}
