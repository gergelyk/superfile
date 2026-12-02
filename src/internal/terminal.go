package internal

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/yorukot/superfile/src/internal/archive"
	"github.com/yorukot/superfile/src/internal/common"
	"github.com/yorukot/superfile/src/internal/remote"
	"github.com/yorukot/superfile/src/internal/ui/filepanel"
	"github.com/yorukot/superfile/src/internal/ui/notify"
	"github.com/yorukot/superfile/src/internal/ui/terminal"
	"github.com/yorukot/superfile/src/pkg/utils"
)

const (
	// terminalFrameDelay merges the bursts of output into one redraw
	terminalFrameDelay = 16 * time.Millisecond
	// terminalEnterDelay is the time the shell gets to run a command before its directory is checked
	terminalEnterDelay = 150 * time.Millisecond
)

// terminalShellMsg carries an event of the pipes between a shell and its file panel
type terminalShellMsg struct {
	session *terminal.Session
	event   terminal.ShellEvent
}

// terminalUpdateMsg tells that the screen of a terminal changed, or that its shell ended
type terminalUpdateMsg struct {
	session *terminal.Session
	exited  bool
}

// terminalCwdMsg carries the directory of a shell
type terminalCwdMsg struct {
	session *terminal.Session
	cwd     string
}

// terminalPollMsg is the periodic check of the directory of the shell
type terminalPollMsg struct{}

const terminalQuickReopen = 200 * time.Millisecond

func waitTerminal(s *terminal.Session) tea.Cmd {
	return func() tea.Msg {
		select {
		case <-s.Updates():
			time.Sleep(terminalFrameDelay)
			return terminalUpdateMsg{session: s}
		case <-s.Done():
			return terminalUpdateMsg{session: s, exited: true}
		}
	}
}

func checkTerminalCwd(s *terminal.Session, delay time.Duration) tea.Cmd {
	return func() tea.Msg {
		time.Sleep(delay)
		cwd, _ := s.Cwd()
		return terminalCwdMsg{session: s, cwd: cwd}
	}
}

// terminalSize is the size of the screen. The small terminal takes the place of the footer and of the path
// bar below it. The large one covers the whole window.
func (m *model) terminalSize() (int, int) {
	if !m.terminalLarge {
		return m.fullWidth, m.footerHeight + common.BorderPadding + utils.PathBarHeight
	}
	return m.fullWidth, m.fullHeight
}

func (m *model) resizeTerminals() {
	w, h := m.terminalSize()
	if m.footerHeight <= 0 {
		return
	}
	for i := range m.fileModel.FilePanels {
		if t := m.fileModel.FilePanels[i].Terminal; t != nil {
			t.Resize(w, h)
		}
	}
}

// focusedTerminal is the shell of the focused file panel
func (m *model) focusedTerminal() *terminal.Session {
	return m.getFocusedFilePanel().Terminal
}

// localDir tells whether the shell can be in the directory
func localDir(dir string) bool {
	_, _, inArchive := archive.Split(dir)
	return !inArchive && !remote.IsPath(dir)
}

func samePath(a, b string) bool {
	if a == b {
		return true
	}
	ra, errA := filepath.EvalSymlinks(a)
	rb, errB := filepath.EvalSymlinks(b)
	return errA == nil && errB == nil && ra == rb
}

// terminalCommand tells what to run for the panel: a local shell, an ssh session or a shell in a container.
// The shell of the panel is closed if it is for another host. argv is nil if the panel keeps its shell.
func (m *model) terminalCommand(panel *filepanel.Model) ([]string, string, string, error) {
	host, rel, isRemote := remote.Split(panel.Location)
	if isRemote && host.IsWebDAV() {
		return nil, "", "", errors.New("a terminal is not available on a WebDAV server")
	}
	target := ""
	if isRemote {
		target = host.String()
	}
	if panel.Terminal != nil && panel.Terminal.Target != target {
		panel.Terminal.Close()
		panel.Terminal = nil
	}
	if panel.Terminal != nil {
		return nil, "", target, nil
	}
	if isRemote {
		argv, err := remoteShellCommand(host, rel)
		return argv, "", target, err
	}
	dir := panel.Location
	if !localDir(dir) {
		// inside an archive the shell starts next to the archive file
		if archiveFile, _, inArchive := archive.Split(dir); inArchive && !remote.IsPath(dir) {
			dir = filepath.Dir(archiveFile)
		} else {
			dir = m.lastLocalDir()
		}
	}
	return terminal.ShellCommand(common.Config.TerminalShell), dir, target, nil
}

// terminalFromFiles handles the terminal keys in the file panel. A key hit shortly after the terminal was
// closed (or defocused, for the large key) reopens it in the same size and types the key into it, so that
// hitting the key twice quickly in the terminal inserts the character.
func (m *model) terminalFromFiles(large bool, key string) tea.Cmd {
	typed := ""
	switch {
	case !large && !m.terminalOpen && time.Since(m.terminalClosedAt) < terminalQuickReopen:
		large, typed = m.terminalClosedLarge, key
	case large && m.terminalOpen && m.terminalBlur && time.Since(m.terminalBlurAt) < terminalQuickReopen:
		large, typed = m.terminalBlurLarge, key
	case !large && m.terminalOpen:
		large = m.terminalLarge
	}
	cmd := m.toggleTerminal(large)
	if s := m.focusedTerminal(); typed != "" && m.terminalOpen && s != nil {
		r := []rune(typed)[0]
		s.SendKey(uv.KeyPressEvent{Text: typed, Code: r})
	}
	return cmd
}

// closeTerminal hides the terminal, the footer returns to the state it had before the terminal was opened
func (m *model) closeTerminal() {
	m.terminalOpen = false
	m.terminalClosedAt = time.Now()
	m.terminalClosedLarge = m.terminalLarge
}

// toggleTerminal shows the terminal of the focused panel over the footer. The shell is started on first use,
// and it keeps running while the terminal is hidden.
func (m *model) toggleTerminal(large bool) tea.Cmd {
	if m.terminalOpen && !m.terminalBlur {
		m.closeTerminal()
		return nil
	}
	if m.terminalOpen && m.focusedTerminal() != nil {
		// the terminal is visible without focus, give it the keys back
		m.terminalBlur = false
		m.terminalLarge = large
		m.resizeTerminals()
		return nil
	}
	m.terminalOpen = false
	m.terminalBlur = false
	m.terminalLarge = large
	panel := m.getFocusedFilePanel()
	argv, dir, target, err := m.terminalCommand(panel)
	if err != nil {
		m.showNotify("No terminal", err.Error(), notify.NoAction)
		return nil
	}
	w, h := m.terminalSize()
	cmd := m.peekFooter()
	if panel.Terminal == nil {
		shellArgv, details := m.shellDetailsPipe(argv, target)
		s, err := terminal.Start(shellArgv, dir, w, h)
		if err != nil {
			terminal.RemoveDetailsPipe(details)
			m.showNotify("Cannot start the terminal", err.Error(), notify.NoAction)
			return cmd
		}
		s.Target = target
		panel.Terminal = s
		cmd = tea.Batch(cmd, waitTerminal(s))
		if common.Config.ShellIntegration && target == "" {
			s.StartShellLink(details, common.Config.ShellCdInp, common.Config.ShellCdOut)
			cmd = tea.Batch(cmd, waitShellEvent(s))
		}
		if common.Config.TerminalCdShell && localDir(panel.Location) {
			s.Chdir(panel.Location, cdCommand())
		}
	} else if common.Config.TerminalCdShell && localDir(panel.Location) {
		cwd, ok := panel.Terminal.Cwd()
		if common.Config.TerminalCdOnOpen || (ok && !samePath(cwd, panel.Location)) {
			panel.Terminal.Chdir(panel.Location, cdCommand())
		}
	}
	m.resizeTerminals()
	m.terminalOpen = true
	m.terminalBlur = false
	if terminalTimerEnabled() && !m.terminalPolling {
		m.terminalPolling = true
		cmd = tea.Batch(cmd, terminalPollCmd())
	}
	return cmd
}

// shellDetailsPipe makes the pipe where the shell reports its details, and puts its path into the command
func (m *model) shellDetailsPipe(argv []string, target string) ([]string, string) {
	if !common.Config.ShellIntegration || target != "" {
		return argv, ""
	}
	if !slices.ContainsFunc(argv, func(a string) bool { return strings.Contains(a, terminal.DetailsPlaceholder) }) {
		return argv, ""
	}
	p, err := terminal.NewDetailsPipe()
	if err != nil {
		m.showNotify("Shell integration failed", err.Error(), notify.NoAction)
		return argv, ""
	}
	out := make([]string, len(argv))
	for i, a := range argv {
		out[i] = strings.ReplaceAll(a, terminal.DetailsPlaceholder, p)
	}
	return out, p
}

func waitShellEvent(s *terminal.Session) tea.Cmd {
	events := s.ShellEvents()
	if events == nil {
		return nil
	}
	return func() tea.Msg {
		ev, ok := <-events
		if !ok {
			return nil
		}
		return terminalShellMsg{session: s, event: ev}
	}
}

// handleShellEvent makes the panel of the shell go to the directory that the shell reported
func (m *model) handleShellEvent(msg terminalShellMsg) tea.Cmd {
	if msg.event.Path != "" {
		for i := range m.fileModel.FilePanels {
			panel := &m.fileModel.FilePanels[i]
			if panel.Terminal != msg.session {
				continue
			}
			// The shell is there already, so it does not get the directory back
			msg.session.MarkSynced(msg.event.Path)
			if !samePath(msg.event.Path, panel.Location) {
				if err := panel.UpdateCurrentFilePanelDir(msg.event.Path); err != nil {
					m.showNotify("Cannot follow the shell", err.Error(), notify.NoAction)
				}
			}
			break
		}
	}
	return waitShellEvent(msg.session)
}

// syncShellCd writes the directory of every file panel to its shell, when it is not there yet
func (m *model) syncShellCd() {
	if !common.Config.ShellIntegration {
		return
	}
	for i := range m.fileModel.FilePanels {
		panel := &m.fileModel.FilePanels[i]
		if panel.Terminal != nil && localDir(panel.Location) {
			panel.Terminal.SyncCd(panel.Location)
		}
	}
}

// cdCommand is the command typed into the shell to change its directory
func cdCommand() string {
	if !strings.Contains(common.Config.TerminalCdCommand, "{path}") {
		return "cd {path}"
	}
	return common.Config.TerminalCdCommand
}

func terminalTimerEnabled() bool {
	return common.Config.TerminalFollowOnTimer && common.Config.TerminalCwdPollSeconds > 0
}

func terminalPollCmd() tea.Cmd {
	interval := time.Duration(common.Config.TerminalCwdPollSeconds) * time.Second
	return tea.Tick(interval, func(time.Time) tea.Msg { return terminalPollMsg{} })
}

func (m *model) handleTerminalPoll() tea.Cmd {
	s := m.focusedTerminal()
	if !m.terminalOpen || s == nil || !terminalTimerEnabled() {
		m.terminalPolling = false
		return nil
	}
	return tea.Batch(checkTerminalCwd(s, 0), terminalPollCmd())
}

// handleTerminalCwd makes the panel of the shell follow the directory of the shell
func (m *model) handleTerminalCwd(msg terminalCwdMsg) {
	if msg.cwd == "" || msg.cwd == msg.session.LastCwd {
		return
	}
	for i := range m.fileModel.FilePanels {
		panel := &m.fileModel.FilePanels[i]
		if panel.Terminal != msg.session {
			continue
		}
		msg.session.LastCwd = msg.cwd
		if samePath(msg.cwd, panel.Location) {
			return
		}
		if err := panel.UpdateCurrentFilePanelDir(msg.cwd); err != nil {
			m.showNotify("Cannot follow the terminal", err.Error(), notify.NoAction)
		}
		return
	}
}

func (m *model) handleTerminalMsg(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.PasteMsg:
		if m.terminalOpen && !m.terminalBlur && m.focusedTerminal() != nil {
			m.focusedTerminal().Paste(msg.Content)
		}
	case terminalUpdateMsg:
		return m.handleTerminalUpdate(msg)
	case terminalCwdMsg:
		m.handleTerminalCwd(msg)
	case terminalPollMsg:
		return m.handleTerminalPoll()
	case terminalShellMsg:
		return m.handleShellEvent(msg)
	}
	return nil
}

func (m *model) handleTerminalUpdate(msg terminalUpdateMsg) tea.Cmd {
	if !msg.exited {
		return waitTerminal(msg.session)
	}
	msg.session.Close()
	for i := range m.fileModel.FilePanels {
		if m.fileModel.FilePanels[i].Terminal != msg.session {
			continue
		}
		m.fileModel.FilePanels[i].Terminal = nil
		if i == m.fileModel.FocusedPanelIndex {
			m.terminalOpen = false
		}
	}
	return nil
}

func (m *model) closeTerminals() {
	for i := range m.fileModel.FilePanels {
		if t := m.fileModel.FilePanels[i].Terminal; t != nil {
			t.Close()
		}
	}
}

// terminalKey passes the keys to the shell, only the toggle key is kept for superfile
func (m *model) terminalKey(msg tea.KeyPressMsg) tea.Cmd {
	if slices.Contains(common.Hotkeys.TerminalToFiles, msg.String()) {
		m.terminalBlur = true
		m.terminalBlurAt = time.Now()
		m.terminalBlurLarge = m.terminalLarge
		if m.terminalLarge {
			m.terminalLarge = false
			m.resizeTerminals()
		}
		return nil
	}
	if slices.Contains(common.Hotkeys.ToggleTerminal, msg.String()) ||
		slices.Contains(common.Hotkeys.ToggleTerminalLarge, msg.String()) {
		m.closeTerminal()
		return nil
	}
	s := m.focusedTerminal()
	s.SendKey(uv.KeyPressEvent{
		Text:        msg.Text,
		Mod:         msg.Mod,
		Code:        msg.Code,
		ShiftedCode: msg.ShiftedCode,
		BaseCode:    msg.BaseCode,
		IsRepeat:    msg.IsRepeat,
	})
	if msg.Code == tea.KeyEnter && common.Config.TerminalFollowOnEnter {
		return checkTerminalCwd(s, terminalEnterDelay)
	}
	return nil
}

func (m *model) terminalRender() string {
	w, _ := m.terminalSize()
	lines := m.focusedTerminal().Lines()
	for i, line := range lines {
		if pad := w - ansi.StringWidth(line); pad > 0 {
			line += strings.Repeat(" ", pad)
		}
		lines[i] = line + ansi.ResetStyle
	}
	return strings.Join(lines, "\n")
}

// terminalCursor places the cursor of the shell on the screen
func (m *model) terminalCursor() *tea.Cursor {
	s := m.focusedTerminal()
	if !m.terminalOpen || m.terminalBlur || s == nil || m.anyModalOpen() {
		return nil
	}
	x, y, visible := s.Cursor()
	if !visible {
		return nil
	}
	_, h := m.terminalSize()
	return tea.NewCursor(x, m.fullHeight-h+y)
}
