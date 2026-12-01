//go:build !windows

package filepreview

import (
	"errors"
	"time"

	"golang.org/x/sys/unix"
)

// readWithTimeout reads from the file descriptor, and fails if nothing arrives in time
func readWithTimeout(fd int, buf []byte, timeout time.Duration) (int, error) {
	if timeout <= 0 {
		return 0, errors.New("timed out")
	}
	fds := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}} //nolint:gosec // file descriptors fit
	for {
		n, err := unix.Poll(fds, int(timeout.Milliseconds()))
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil {
			return 0, err
		}
		if n == 0 {
			return 0, errors.New("timed out")
		}
		return unix.Read(fd, buf)
	}
}
