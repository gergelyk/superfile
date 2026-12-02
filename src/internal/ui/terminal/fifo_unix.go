//go:build !windows

package terminal

import "golang.org/x/sys/unix"

const fifoPerm = 0o600

func mkfifo(p string) error { return unix.Mkfifo(p, fifoPerm) }
