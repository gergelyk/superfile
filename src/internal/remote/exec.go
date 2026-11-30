package remote

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

// Exec runs the shell command on the server in the given remote directory.
// It returns the exit status and the combined output.
func Exec(dirPath string, command string, timeout time.Duration) (int, string, error) {
	h, rel, err := resolve(dirPath)
	if err != nil {
		return -1, "", err
	}
	if h.IsDocker() {
		if err = ConnectDocker(h); err != nil {
			return -1, "", err
		}
	}
	mu.Lock()
	s := sessions[h]
	mu.Unlock()
	if s == nil {
		return -1, "", fmt.Errorf("%w: %s", ErrNotConnected, h)
	}
	if d, ok := s.be.(*dockerBackend); ok {
		code, out, execErr := d.execIn(rel, command, timeout)
		return code, out, wrapErr(h, execErr)
	}
	if s.ssh == nil {
		return -1, "", errors.New("commands cannot be run on WebDAV servers")
	}
	sess, err := s.ssh.NewSession()
	if err != nil {
		return -1, "", wrapErr(h, err)
	}
	defer sess.Close()

	type result struct {
		out []byte
		err error
	}
	done := make(chan result, 1)
	go func() {
		out, err := sess.CombinedOutput("cd " + shellQuote(rel) + " && " + command)
		done <- result{out, err}
	}()

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	select {
	case <-ctx.Done():
		_ = sess.Close()
		return -1, "", ctx.Err()
	case r := <-done:
		var exitErr *ssh.ExitError
		switch {
		case r.err == nil:
			return 0, string(r.out), nil
		case errors.As(r.err, &exitErr):
			return exitErr.ExitStatus(), string(r.out), nil
		default:
			return -1, string(r.out), wrapErr(h, r.err)
		}
	}
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
