//go:build windows

package filepreview

import (
	"errors"
	"time"
)

// readWithTimeout is not available, so the terminal is not probed on Windows
func readWithTimeout(int, []byte, time.Duration) (int, error) {
	return 0, errors.New("not supported")
}
