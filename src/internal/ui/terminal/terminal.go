// Package terminal runs a shell in a pseudo terminal and keeps its screen in a virtual terminal.
package terminal

import (
	"errors"
	"io"
	"log/slog"
	"math"
	"os"
	"os/exec"
	"strings"
	"sync"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/vt"
	"github.com/creack/pty"
)

const (
	readBufferSize = 32 * 1024
	termEnv        = "TERM=xterm-256color"
	fallbackShell  = "/bin/sh"
)

// Session is a running shell and the screen it draws.
type Session struct {
	mu      sync.Mutex
	emu     *vt.Emulator
	ptmx    *os.File
	cmd     *exec.Cmd
	updates chan struct{}
	done    chan struct{}
	closed  sync.Once

	// Target is the remote host of the session, empty for a local shell. The directory of a remote shell
	// is not known, so it is not followed.
	Target string

	// LastCwd is the last working directory of the shell that was seen
	LastCwd string

	link shellLink
}

// ShellCommand returns the program and arguments of the shell. The configured value is used if it is not empty,
// then $SHELL and then /bin/sh.
func ShellCommand(configured string) []string {
	if fields := strings.Fields(configured); len(fields) > 0 {
		return fields
	}
	if shell := os.Getenv("SHELL"); shell != "" {
		return []string{shell}
	}
	return []string{fallbackShell}
}

func winsize(width, height int) *pty.Winsize {
	return &pty.Winsize{
		Rows: uint16(min(height, math.MaxUint16)), //nolint:gosec // limited above
		Cols: uint16(min(width, math.MaxUint16)),  //nolint:gosec // limited above
	}
}

// Start runs the shell in dir, on a screen of the given size.
func Start(shell []string, dir string, width, height int) (*Session, error) {
	if len(shell) == 0 {
		return nil, errors.New("no shell command")
	}
	width, height = max(width, 1), max(height, 1)
	cmd := exec.Command(shell[0], shell[1:]...) //nolint:gosec // The shell is chosen by the user
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), termEnv)
	ptmx, err := pty.StartWithSize(cmd, winsize(width, height))
	if err != nil {
		return nil, err
	}
	s := &Session{
		emu:     vt.NewEmulator(width, height),
		ptmx:    ptmx,
		cmd:     cmd,
		updates: make(chan struct{}, 1),
		done:    make(chan struct{}),
	}
	go s.readOutput()
	go s.forwardReplies()
	go func() {
		_ = cmd.Wait()
	}()
	return s, nil
}

// readOutput feeds what the shell prints to the screen until the shell ends.
func (s *Session) readOutput() {
	defer close(s.done)
	buf := make([]byte, readBufferSize)
	for {
		n, err := s.ptmx.Read(buf)
		if n > 0 {
			s.mu.Lock()
			_, _ = s.emu.Write(buf[:n])
			s.mu.Unlock()
			select {
			case s.updates <- struct{}{}:
			default:
			}
		}
		if err != nil {
			return
		}
	}
}

// forwardReplies sends the answers of the virtual terminal (and the keys) to the shell.
func (s *Session) forwardReplies() {
	_, err := io.Copy(s.ptmx, s.emu)
	if err != nil && !errors.Is(err, io.ErrClosedPipe) && !errors.Is(err, os.ErrClosed) {
		slog.Debug("Terminal input stopped", "error", err)
	}
}

// Updates receives a value when the screen changed. Values are merged when nobody is waiting.
func (s *Session) Updates() <-chan struct{} { return s.updates }

// Done is closed when the shell has ended.
func (s *Session) Done() <-chan struct{} { return s.done }

// Resize changes the size of the screen and of the pseudo terminal.
func (s *Session) Resize(width, height int) {
	width, height = max(width, 1), max(height, 1)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.emu.Width() == width && s.emu.Height() == height {
		return
	}
	s.emu.Resize(width, height)
	if err := pty.Setsize(s.ptmx, winsize(width, height)); err != nil {
		slog.Debug("Cannot resize the terminal", "error", err)
	}
}

// SendKey passes a key press to the shell.
func (s *Session) SendKey(key uv.KeyPressEvent) {
	s.emu.SendKey(key)
}

// Chdir types a cd command into the shell. The {path} placeholder of command is replaced with the quoted
// directory. It does nothing while a program runs in the foreground.
func (s *Session) Chdir(dir, command string) {
	if s.Target != "" || !s.Idle() {
		return
	}
	quoted := "'" + strings.ReplaceAll(dir, "'", `'\''`) + "'"
	// Ctrl+U clears what was typed
	s.emu.SendText("\x15" + strings.ReplaceAll(command, "{path}", quoted) + "\r")
}

// Paste passes pasted text to the shell.
func (s *Session) Paste(text string) {
	s.emu.Paste(text)
}

// Lines returns the rows of the screen, with styles as ANSI sequences.
func (s *Session) Lines() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return strings.Split(s.emu.Render(), "\n")
}

// Cursor returns the position of the cursor on the screen, and whether it is visible.
func (s *Session) Cursor() (int, int, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	pos := s.emu.CursorPosition()
	return pos.X, pos.Y, !s.emu.CursorHidden()
}

// Close ends the shell and releases the resources.
func (s *Session) Close() {
	s.closed.Do(func() {
		s.link.shutdown()
		if s.cmd.Process != nil {
			_ = s.cmd.Process.Kill()
		}
		_ = s.ptmx.Close()
		_ = s.emu.Close()
	})
}
