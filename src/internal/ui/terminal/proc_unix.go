//go:build !windows

package terminal

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

const lsofTimeout = 2 * time.Second

// Cwd returns the working directory of the shell.
func (s *Session) Cwd() (string, bool) {
	if s.Target != "" {
		return "", false
	}
	pid := s.cmd.Process.Pid
	if runtime.GOOS == "linux" {
		dir, err := os.Readlink(fmt.Sprintf("/proc/%d/cwd", pid))
		return dir, err == nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), lsofTimeout)
	defer cancel()
	//nolint:gosec // only the pid is passed
	out, err := exec.CommandContext(ctx, "lsof", "-a", "-d", "cwd", "-Fn", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		return "", false
	}
	for line := range strings.SplitSeq(string(out), "\n") {
		if dir, ok := strings.CutPrefix(line, "n"); ok {
			return dir, true
		}
	}
	return "", false
}

// Idle tells whether the shell waits for a command, and no program runs in the foreground.
func (s *Session) Idle() bool {
	conn, err := s.ptmx.SyscallConn()
	if err != nil {
		return false
	}
	pgrp := -1
	ctrlErr := conn.Control(func(fd uintptr) {
		if p, ioErr := unix.IoctlGetInt(int(fd), unix.TIOCGPGRP); ioErr == nil {
			pgrp = p
		}
	})
	return ctrlErr == nil && pgrp == s.cmd.Process.Pid
}
