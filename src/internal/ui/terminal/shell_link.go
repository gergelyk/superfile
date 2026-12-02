package terminal

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

const (
	// DetailsPlaceholder is replaced in the shell command with the path of the pipe, where the shell
	// reports its pid
	DetailsPlaceholder = "{SPF_SHELL_DETAILS}"
	pidPlaceholder     = "{SHELL_PID}"

	linkPollInterval = 100 * time.Millisecond
	linkWaitTimeout  = 30 * time.Second
	linkWriteRetries = 50
	linkEventBuffer  = 64
)

var (
	detailsSeq atomic.Int64            //nolint:gochecknoglobals // shared app state
	pipesMu    sync.Mutex              //nolint:gochecknoglobals // shared app state
	pipes      = map[string]struct{}{} //nolint:gochecknoglobals // shared app state
)

// ShellEvent is something that the shell told through the pipes.
type ShellEvent struct {
	// Path is the directory the shell changed to. It is empty when the pipes became ready.
	Path string
}

// shellLink is the two way link of the file panel with the shell, made of named pipes that the shell creates.
type shellLink struct {
	mu      sync.Mutex
	started bool
	details string
	ready   bool
	stopped bool
	synced  string
	inp     string
	out     string
	pending string
	writing bool
	events  chan ShellEvent
	stop    chan struct{}
	open    []*os.File
}

// NewDetailsPipe creates the named pipe where the shell writes its details. The name has the pid of
// superfile and a number that is unique in it.
func NewDetailsPipe() (string, error) {
	p := filepath.Join(os.TempDir(), fmt.Sprintf("spf-shell-details-%d-%d", os.Getpid(), detailsSeq.Add(1)))
	_ = os.Remove(p)
	if err := mkfifo(p); err != nil {
		return "", err
	}
	pipesMu.Lock()
	pipes[p] = struct{}{}
	pipesMu.Unlock()
	return p, nil
}

// RemoveDetailsPipe removes a pipe made by NewDetailsPipe
func RemoveDetailsPipe(p string) {
	if p == "" {
		return
	}
	_ = os.Remove(p)
	pipesMu.Lock()
	delete(pipes, p)
	pipesMu.Unlock()
}

// trackShellPipe remembers a pipe made by the shell, so that it is removed when the link ends
func trackShellPipe(p string) {
	if p == "" {
		return
	}
	pipesMu.Lock()
	pipes[p] = struct{}{}
	pipesMu.Unlock()
}

// removeShellPipe removes a pipe of the shell, but never a file that is not a named pipe
func removeShellPipe(p string) {
	if p == "" {
		return
	}
	if fi, err := os.Lstat(p); err == nil && fi.Mode()&os.ModeNamedPipe != 0 {
		_ = os.Remove(p)
	}
	pipesMu.Lock()
	delete(pipes, p)
	pipesMu.Unlock()
}

// CleanUpPipes removes the details pipes that are left
func CleanUpPipes() {
	pipesMu.Lock()
	defer pipesMu.Unlock()
	for p := range pipes {
		if fi, err := os.Lstat(p); err == nil && fi.Mode()&os.ModeNamedPipe != 0 {
			_ = os.Remove(p)
		}
	}
	clear(pipes)
}

// StartShellLink waits for the details of the shell in the pipe at details, and then opens the pipes that the
// shell made. When details is empty, the pid of the started process is used. Paths without a directory are
// in the temporary directory, {SHELL_PID} is replaced with the pid of the shell. An empty path turns off
// that direction.
func (s *Session) StartShellLink(details, inpTemplate, outTemplate string) {
	l := &s.link
	l.mu.Lock()
	l.started = true
	l.details = details
	l.events = make(chan ShellEvent, linkEventBuffer)
	l.stop = make(chan struct{})
	l.mu.Unlock()
	go s.runShellLink(details, inpTemplate, outTemplate)
}

// ShellEvents returns the channel of the events, nil when the link was not started. It is closed when the
// link ends.
func (s *Session) ShellEvents() <-chan ShellEvent {
	s.link.mu.Lock()
	defer s.link.mu.Unlock()
	if !s.link.started {
		return nil
	}
	return s.link.events
}

func (l *shellLink) track(f *os.File) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.stopped {
		_ = f.Close()
		return false
	}
	l.open = append(l.open, f)
	return true
}

func (l *shellLink) shutdown() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.started || l.stopped {
		return
	}
	l.stopped = true
	RemoveDetailsPipe(l.details)
	close(l.stop)
	for _, f := range l.open {
		_ = f.Close()
	}
	removeShellPipe(l.inp)
	removeShellPipe(l.out)
}

func resolvePipePath(template string, pid int) string {
	if template == "" {
		return ""
	}
	p := strings.ReplaceAll(template, pidPlaceholder, strconv.Itoa(pid))
	if !filepath.IsAbs(p) {
		p = filepath.Join(os.TempDir(), p)
	}
	return p
}

func (s *Session) readShellPid(details string) (int, error) {
	if details == "" {
		return s.cmd.Process.Pid, nil
	}
	defer RemoveDetailsPipe(details)
	// Opened for both reading and writing, so that it neither blocks nor ends before the shell writes
	f, err := os.OpenFile(details, os.O_RDWR, 0)
	if err != nil {
		return 0, err
	}
	if !s.link.track(f) {
		return 0, errors.New("session closed")
	}
	line, err := bufio.NewReader(f).ReadString('\n')
	if err != nil {
		return 0, err
	}
	var info struct {
		Pid int `json:"pid"`
	}
	if err = json.Unmarshal([]byte(line), &info); err != nil {
		return 0, err
	}
	if info.Pid <= 0 {
		return 0, errors.New("no pid in the details of the shell")
	}
	return info.Pid, nil
}

// waitForPipe waits until the shell makes the named pipe. It must not be made here, as the shell would fail.
func (l *shellLink) waitForPipe(p string) bool {
	deadline := time.Now().Add(linkWaitTimeout)
	for time.Now().Before(deadline) {
		if info, err := os.Stat(p); err == nil && info.Mode()&os.ModeNamedPipe != 0 {
			return true
		}
		select {
		case <-l.stop:
			return false
		case <-time.After(linkPollInterval):
		}
	}
	return false
}

func (s *Session) runShellLink(details, inpTemplate, outTemplate string) {
	l := &s.link
	defer close(l.events)
	pid, err := s.readShellPid(details)
	if err != nil {
		slog.Warn("Cannot get the details of the shell", "error", err)
		return
	}
	l.mu.Lock()
	l.inp = resolvePipePath(inpTemplate, pid)
	l.out = resolvePipePath(outTemplate, pid)
	trackShellPipe(l.inp)
	trackShellPipe(l.out)
	l.ready = true
	l.synced = ""
	l.mu.Unlock()
	l.send(ShellEvent{})

	out := resolvePipePath(outTemplate, pid)
	if out == "" {
		return
	}
	if !l.waitForPipe(out) {
		slog.Warn("The shell did not make the pipe", "path", out)
		return
	}
	// Opened for both reading and writing, so that the shell can always open it for writing
	f, err := os.OpenFile(out, os.O_RDWR, 0)
	if err != nil {
		slog.Warn("Cannot open the pipe of the shell", "path", out, "error", err)
		return
	}
	if !l.track(f) {
		return
	}
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		if path := strings.TrimSpace(scanner.Text()); path != "" && !l.send(ShellEvent{Path: path}) {
			return
		}
	}
}

func (l *shellLink) send(ev ShellEvent) bool {
	select {
	case l.events <- ev:
		return true
	case <-l.stop:
		return false
	}
}

// MarkSynced tells that the shell is in dir, so that dir is not written back to it.
func (s *Session) MarkSynced(dir string) {
	s.link.mu.Lock()
	s.link.synced = dir
	s.link.mu.Unlock()
}

// SyncCd writes dir to the shell, unless the shell is known to be there. It does nothing before the
// pipes are ready.
func (s *Session) SyncCd(dir string) {
	l := &s.link
	l.mu.Lock()
	if !l.ready || l.inp == "" || l.synced == dir || strings.Contains(dir, "\n") {
		l.mu.Unlock()
		return
	}
	l.synced = dir
	l.pending = dir
	start := !l.writing
	l.writing = true
	l.mu.Unlock()
	if start {
		go l.flush()
	}
}

// flush writes the latest directory until there is nothing pending. The pipe has no reader when the shell
// does not wait for it yet, so opening is retried.
func (l *shellLink) flush() {
	for {
		l.mu.Lock()
		dir, inp := l.pending, l.inp
		l.pending = ""
		if dir == "" {
			l.writing = false
			l.mu.Unlock()
			return
		}
		l.mu.Unlock()
		l.writeLine(inp, dir)
	}
}

func (l *shellLink) writeLine(inp, dir string) {
	for range linkWriteRetries {
		// O_NONBLOCK makes open fail with ENXIO when nobody reads, instead of blocking
		f, err := os.OpenFile(inp, os.O_WRONLY|syscall.O_NONBLOCK, 0)
		if err == nil {
			_, err = f.WriteString(dir + "\n")
			_ = f.Close()
			if err != nil {
				slog.Debug("Cannot write to the pipe of the shell", "path", inp, "error", err)
			}
			return
		}
		if !errors.Is(err, syscall.ENXIO) && !errors.Is(err, os.ErrNotExist) {
			slog.Debug("Cannot open the pipe of the shell", "path", inp, "error", err)
			return
		}
		select {
		case <-l.stop:
			return
		case <-time.After(linkPollInterval):
		}
	}
	slog.Debug("Nobody reads the pipe of the shell", "path", inp)
}
