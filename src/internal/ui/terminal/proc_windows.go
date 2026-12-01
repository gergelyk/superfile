//go:build windows

package terminal

// Cwd is not available on Windows.
func (s *Session) Cwd() (string, bool) { return "", false }

// Idle is not available on Windows.
func (s *Session) Idle() bool { return false }
