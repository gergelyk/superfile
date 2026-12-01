package internal

import (
	"log/slog"
	"os/exec"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/yorukot/superfile/src/internal/common"
	"github.com/yorukot/superfile/src/internal/remote"
	"github.com/yorukot/superfile/src/internal/ui/notify"
)

const (
	defaultDiffTool = "kdiff3"
	minDiffItems    = 2
	maxDiffItems    = 3
)

// diffToolParts returns the configured diff tool split into the command and its arguments
func diffToolParts() []string {
	parts := strings.Fields(common.Config.DiffTool)
	if len(parts) == 0 {
		parts = []string{defaultDiffTool}
	}
	return parts
}

// diffTargets returns what is compared: the selected items of all panels, or, when nothing is selected,
// the focused item of every panel
func (m *model) diffTargets() []string {
	var selected, focused []string
	for i := range m.fileModel.FilePanels {
		p := &m.fileModel.FilePanels[i]
		selected = append(selected, p.GetSelectedLocationsSortedAsVisible()...)
		if loc := p.GetFocusedItem().Location; loc != "" {
			focused = append(focused, loc)
		}
	}
	if len(selected) > 0 {
		return selected
	}
	return focused
}

// diffSelected compares 2 or 3 files or directories with the external diff tool
func (m *model) diffSelected() tea.Cmd {
	targets := m.diffTargets()
	if len(targets) < minDiffItems || len(targets) > maxDiffItems {
		m.showNotify("Diff", "Select 2 or 3 files or directories, in one panel or in several panels",
			notify.NoAction)
		return nil
	}
	for _, t := range targets {
		if remote.IsPath(t) {
			m.showNotify("Diff", "Remote items cannot be compared, copy them locally first", notify.NoAction)
			return nil
		}
	}
	parts := diffToolParts()
	return m.runDiff(exec.Command(parts[0], append(parts[1:], targets...)...)) //nolint:gosec // user-configurable
}

// diffSelectedTerminal compares 2 files in the terminal with difftastic, or with diff when it is missing
func (m *model) diffSelectedTerminal() tea.Cmd {
	targets := m.diffTargets()
	if len(targets) != minDiffItems {
		m.showNotify("Diff", "Select 2 files, in one panel or in several panels", notify.NoAction)
		return nil
	}
	for _, t := range targets {
		if remote.IsPath(t) {
			m.showNotify("Diff", "Remote items cannot be compared, copy them locally first", notify.NoAction)
			return nil
		}
	}
	script := `diff "$1" "$2" | less -R`
	if _, err := exec.LookPath("difft"); err == nil {
		script = `difft --display inline --color always "$1" "$2" | less -R`
	}
	cmd := exec.Command("sh", append([]string{"-c", script, "sh"}, targets...)...) //nolint:gosec // fixed script
	return tea.ExecProcess(cmd, func(err error) tea.Msg { return editorFinishedMsg{err} })
}

// gitDiffCmd shows the changes (against HEAD) of the selected items, or of the whole repository
func (m *model) gitDiffCmd(dir string) tea.Cmd {
	dir, paths := m.gitDiffScope(dir)
	parts := diffToolParts()
	toolArgs := []string{
		"difftool",
		"--dir-diff",
		"--no-symlinks",
		"--no-prompt",
		"--extcmd",
		strings.Join(parts, " "),
		"HEAD",
	}
	if len(paths) > 0 {
		toolArgs = append(toolArgs, "--")
		toolArgs = append(toolArgs, paths...)
	}
	if !m.gitHasChanges(dir, paths) {
		return nil
	}
	cmd := exec.Command("git", toolArgs...)
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), "GIT_TERMINAL_PROMPT=0")
	return m.runDiff(cmd)
}

// gitDiffScope returns the directory and the selected paths that a git diff covers
func (m *model) gitDiffScope(dir string) (string, []string) {
	paths := m.getFocusedFilePanel().GetSelectedLocationsSortedAsVisible()
	if len(paths) == 0 {
		dir = findGitRoot(dir)
	}
	return dir, paths
}

// gitHasChanges tells whether there is something to diff against HEAD, and notifies when there is not
func (m *model) gitHasChanges(dir string, paths []string) bool {
	args := []string{"diff", "--quiet", "HEAD"}
	if len(paths) > 0 {
		args = append(args, "--")
		args = append(args, paths...)
	}
	check := exec.Command("git", args...)
	check.Dir = dir
	if err := check.Run(); err == nil {
		m.showNotify("Git diff", "There are no changes", notify.NoAction)
		return false
	}
	return true
}

// gitDiffTerminalCmd shows git diff (against HEAD) of the selected items, or of the whole repository,
// piped to diffnav when it is installed
func (m *model) gitDiffTerminalCmd(dir string) tea.Cmd {
	dir, paths := m.gitDiffScope(dir)
	if !m.gitHasChanges(dir, paths) {
		return nil
	}
	script := `git diff HEAD -- "$@"`
	if _, err := exec.LookPath("diffnav"); err == nil {
		script += " | diffnav"
	}
	cmd := exec.Command("sh", append([]string{"-c", script, "sh"}, paths...)...) //nolint:gosec // fixed script
	cmd.Dir = dir
	return tea.ExecProcess(cmd, func(err error) tea.Msg { return editorFinishedMsg{err} })
}

// runDiff starts the diff tool. Terminal tools get the terminal, other tools run on their own.
func (m *model) runDiff(cmd *exec.Cmd) tea.Cmd {
	if common.Config.DiffToolTerminal {
		return tea.ExecProcess(cmd, func(err error) tea.Msg { return editorFinishedMsg{err} })
	}
	reqID := m.nextIoReqCnt()
	return func() tea.Msg {
		if err := cmd.Start(); err != nil {
			slog.Error("Error while starting the diff tool", "error", err)
			return NewNotifyModalMsg(
				notify.New(true, "Cannot start the diff tool", err.Error(), notify.NoAction),
				reqID,
			)
		}
		go func() { _ = cmd.Wait() }()
		return nil
	}
}
