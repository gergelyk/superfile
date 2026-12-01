package internal

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/yorukot/superfile/src/internal/archive"
	"github.com/yorukot/superfile/src/internal/common"
	"github.com/yorukot/superfile/src/internal/remote"
	"github.com/yorukot/superfile/src/internal/ui/filepanel"
	"github.com/yorukot/superfile/src/internal/ui/notify"
)

const (
	// gitInfoRefresh is how often the branch and status shown in a file panel are read again
	gitInfoRefresh  = 3 * time.Second
	gitQuickTimeout = 10 * time.Second
	// commits run hooks and pushes talk to the network
	gitLongTimeout    = 5 * time.Minute
	maxGitOutputLines = 12
	maxGitOutputWidth = 100
	maxGitInfoEntries = 100
	// maxGitRepoScan limits how many entries of a directory are checked for being repositories
	maxGitRepoScan    = 2000
	gitNerdfontBranch = "\ue0a0 "
	gitBoxOff         = "[ ]"
	gitBoxOn          = "[x]"
)

const gitMenuText = ` t   go to the top directory (where .git is)
 b   switch branch
 B   create branch
 c   commit (edit the staging area first)
 C   commit all changes (-a)
 a   amend (edit the staging area first)
 A   amend all changes (-a)
 p   push
 P   push --force-with-lease
 l   log (enter checks out the commit)
 d   git diff piped to diffnav (plain git diff without diffnav)
 D   diff of the selected items, or of the whole repository, in the diff tool
 u   pull (not with uncommitted changes)
 z   switch back to the previous branch
 x   discard changes (checkout -- .)
 X   clean untracked and ignored files (-dffx)`

// gitOpKind tells what the text typed in the git input dialog is used for
type gitOpKind int

const (
	gitBranchCreate gitOpKind = iota
	gitCommit
)

// gitOp describes the git operation that waits for a typed text
type gitOp struct {
	kind        gitOpKind
	dir         string
	all         bool
	amend       bool
	title       string
	confirm     string
	placeholder string
	// prefill is the text that the dialog starts with. An amended commit keeps its message if it is unchanged.
	prefill string
}

// gitEntry is a line of git status
type gitEntry struct {
	x, y byte
	path string
}

func (e gitEntry) staged() bool {
	return e.x != ' ' && e.x != '?' && e.x != '!'
}

func (e gitEntry) unstaged() bool {
	return e.y != ' '
}

func (e gitEntry) detail() string {
	box := gitBoxOff
	switch {
	case e.staged() && e.unstaged():
		box = "[~]"
	case e.staged():
		box = gitBoxOn
	}
	code := e.y
	if e.staged() {
		code = e.x
	}
	words := map[byte]string{
		'M': "modified", 'A': "added", 'D': "deleted", 'R': "renamed", 'C': "copied",
		'T': "type changed", 'U': "conflict", '?': "untracked",
	}
	word := words[code]
	if e.x == 'U' || e.y == 'U' {
		word = words['U']
	}
	return box + " " + word
}

// gitBranch is a local or remote branch
type gitBranch struct {
	name    string
	remote  bool
	current bool
}

// gitStaging is the state of the staging area dialog
type gitStaging struct {
	dir     string
	amend   bool
	lastMsg string
	entries []gitEntry
}

type gitInfoEntry struct {
	text    string
	marks   map[string]filepanel.GitMark
	repos   map[string]common.DirKind
	fetched time.Time
	loading bool
}

// runGit runs git in dir and returns its combined output. It never asks for credentials.
func runGit(dir string, args ...string) (string, error) {
	return runGitOut(dir, gitQuickTimeout, false, args...)
}

// runGitCombined also returns what git prints to stderr, which is where push and pull report progress
func runGitCombined(dir string, timeout time.Duration, args ...string) (string, error) {
	return runGitOut(dir, timeout, true, args...)
}

func runGitOut(dir string, timeout time.Duration, withStderr bool, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0")
	// Warnings on stderr (for example unreadable directories) must not end up in the parsed output
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	text := strings.TrimRight(stdout.String(), "\n")
	if err != nil || withStderr {
		text = strings.TrimRight(text+"\n"+stderr.String(), "\n")
	}
	if ctx.Err() != nil {
		return text, errors.New("git timed out")
	}
	return text, err
}

// findGitRoot returns the closest directory, from dir upwards, that contains .git, or "".
func findGitRoot(dir string) string {
	for d := filepath.Clean(dir); ; d = filepath.Dir(d) {
		if _, err := os.Lstat(filepath.Join(d, ".git")); err == nil {
			return d
		}
		if d == filepath.Dir(d) {
			return ""
		}
	}
}

// formatGitStatus turns the output of "git status --porcelain=v1 -b -z" into the text shown in the file panel:
// branch, ahead/behind and the counts of staged (+), modified (~), untracked (?) and conflicted (!) files.
func formatGitStatus(out string) string {
	header, rest, _ := strings.Cut(out, "\x00")
	if !strings.HasPrefix(header, "## ") {
		return ""
	}
	branch, track := parseGitBranchLine(header[len("## "):])
	staged, modified, untracked, conflicts := countGitEntries(parseGitEntries(rest))
	parts := []string{branch}
	if track != "" {
		parts = append(parts, track)
	}
	counts := []struct {
		sign string
		n    int
	}{{"+", staged}, {"~", modified}, {"?", untracked}, {"!", conflicts}}
	clean := true
	for _, c := range counts {
		if c.n > 0 {
			parts = append(parts, c.sign+strconv.Itoa(c.n))
			clean = false
		}
	}
	if clean {
		parts = append(parts, "✓")
	}
	prefix := ""
	if common.Config.Nerdfont {
		prefix = gitNerdfontBranch
	}
	return prefix + strings.Join(parts, " ")
}

func countGitEntries(entries []gitEntry) (int, int, int, int) {
	var staged, modified, untracked, conflicts int
	for _, e := range entries {
		switch {
		case e.x == '?':
			untracked++
		case e.x == 'U' || e.y == 'U' || (e.x == 'A' && e.y == 'A') || (e.x == 'D' && e.y == 'D'):
			conflicts++
		default:
			if e.staged() {
				staged++
			}
			if e.unstaged() {
				modified++
			}
		}
	}
	return staged, modified, untracked, conflicts
}

// parseGitBranchLine splits "main...origin/main [ahead 1, behind 2]" into the branch and "↑1 ↓2"
func parseGitBranchLine(s string) (string, string) {
	s = strings.TrimPrefix(s, "No commits yet on ")
	s = strings.TrimPrefix(s, "Initial commit on ")
	track := ""
	if i := strings.Index(s, " ["); i >= 0 && strings.HasSuffix(s, "]") {
		track = s[i+2 : len(s)-1]
		s = s[:i]
	}
	if i := strings.Index(s, "..."); i >= 0 {
		s = s[:i]
	}
	if strings.HasPrefix(s, "HEAD (no branch)") {
		s = "detached"
	}
	track = strings.NewReplacer("ahead ", "↑", "behind ", "↓", ", ", " ").Replace(track)
	return s, track
}

// parseGitEntries reads the output of "git status --porcelain=v1 -z"
func parseGitEntries(out string) []gitEntry {
	fields := strings.Split(out, "\x00")
	var entries []gitEntry
	for i := 0; i < len(fields); i++ {
		f := fields[i]
		if len(f) < 4 { //nolint:mnd // "XY " and a name
			continue
		}
		e := gitEntry{x: f[0], y: f[1], path: f[3:]}
		if e.x == 'R' || e.x == 'C' {
			i++ // the original name follows
		}
		entries = append(entries, e)
	}
	return entries
}

func gitUsable(dir string) bool {
	return !remote.IsPath(dir) && !archive.IsLocation(dir)
}

// insideRepo tells whether a .git entry exists in the directory or in one of its parents
func insideRepo(dir string) bool {
	for {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			return true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return false
		}
		dir = parent
	}
}

// gitInfoMsg carries the branch and status of the repository that contains dir
type gitInfoMsg struct {
	BaseMessage

	dir   string
	text  string
	marks map[string]filepanel.GitMark
	repos map[string]common.DirKind
}

func (msg gitInfoMsg) ApplyToModel(m *model) tea.Cmd {
	m.gitInfos[msg.dir] = gitInfoEntry{text: msg.text, marks: msg.marks, repos: msg.repos, fetched: time.Now()}
	return nil
}

func gitInfoCmd(reqID int, dir string) tea.Cmd {
	return func() tea.Msg {
		text := ""
		var marks map[string]filepanel.GitMark
		if root := findGitRoot(dir); root != "" {
			if out, err := runGit(dir, "status", "--porcelain=v1", "-b", "-z"); err == nil {
				text = formatGitStatus(out)
				_, rest, _ := strings.Cut(out, "\x00")
				marks = gitMarks(root, dir, parseGitEntries(rest))
			}
		}
		return gitInfoMsg{BaseMessage: BaseMessage{reqID: reqID}, dir: dir, text: text, marks: marks,
			repos: specialSubDirs(dir)}
	}
}

// specialSubDirs returns the subdirectories of dir that contain .git
func specialSubDirs(dir string) map[string]common.DirKind {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	repos := map[string]common.DirKind{}
	for i, e := range entries {
		if i >= maxGitRepoScan {
			break
		}
		if !e.IsDir() || e.Name() == ".git" {
			continue
		}
		if _, statErr := os.Stat(filepath.Join(dir, e.Name(), ".git")); statErr == nil {
			repos[e.Name()] = common.DirKindRepo
		}
	}
	return repos
}

// Colors of the status marks shown before the names of the files
const (
	gitColorModified  = "#e0af68"
	gitColorStaged    = "#9ece6a"
	gitColorDeleted   = "#f7768e"
	gitColorUntracked = "#7aa2f7"
	gitColorConflict  = "#bb9af7"
)

// gitMarks returns the status mark of every item of dir that is changed or contains changes
func gitMarks(root, dir string, entries []gitEntry) map[string]filepanel.GitMark {
	marks := map[string]filepanel.GitMark{}
	rel, err := filepath.Rel(root, dir)
	if err != nil {
		return marks
	}
	prefix := ""
	if rel != "." {
		prefix = filepath.ToSlash(rel) + "/"
	}
	for _, e := range entries {
		rest, ok := strings.CutPrefix(e.path, prefix)
		if !ok {
			continue
		}
		name, _, nested := strings.Cut(strings.TrimSuffix(rest, "/"), "/")
		if nested {
			marks[name] = filepanel.GitMark{Char: "*", Color: gitColorModified}
			continue
		}
		marks[name] = e.mark()
	}
	return marks
}

// mark is the one character status of the entry
func (e gitEntry) mark() filepanel.GitMark {
	char, color := e.y, gitColorModified
	if e.y == ' ' {
		char, color = e.x, gitColorStaged
	}
	switch {
	case e.x == 'U' || e.y == 'U':
		char, color = 'U', gitColorConflict
	case char == 'D':
		color = gitColorDeleted
	case char == '?':
		color = gitColorUntracked
	}
	return filepanel.GitMark{Char: string(rune(char)), Color: color}
}

// refreshGitInfo shows the known git info in the file panels and reads the outdated ones in the background
func (m *model) refreshGitInfo() tea.Cmd {
	if m.gitInfos == nil || len(m.gitInfos) > maxGitInfoEntries {
		m.gitInfos = make(map[string]gitInfoEntry)
	}
	var cmds []tea.Cmd
	for i := range m.fileModel.FilePanels {
		p := &m.fileModel.FilePanels[i]
		if !gitUsable(p.Location) {
			p.GitInfo, p.GitMarks, p.SpecialDirs, p.Thumbnails = "", nil, nil, filepanel.ThumbnailsNone
			p.GitMarkSpace = false
			continue
		}
		e, known := m.gitInfos[p.Location]
		p.GitInfo, p.GitMarks, p.SpecialDirs = e.text, e.marks, e.repos
		// The room of the marks depends on the directory only, so it never changes when the status arrives
		p.GitMarkSpace = insideRepo(p.Location)
		if e.loading || (known && time.Since(e.fetched) < gitInfoRefresh) {
			continue
		}
		e.loading = true
		m.gitInfos[p.Location] = e
		cmds = append(cmds, gitInfoCmd(m.nextIoReqCnt(), p.Location))
	}
	return tea.Batch(cmds...)
}

// invalidateGitInfo makes the next update read the git info again
func (m *model) invalidateGitInfo() {
	for k, e := range m.thumbInfos {
		e.fetched = time.Time{}
		e.loading = false
		m.thumbInfos[k] = e
	}
	for k, e := range m.gitInfos {
		e.fetched = time.Time{}
		e.loading = false
		m.gitInfos[k] = e
	}
}

// openGitMenu shows the list of the git actions for the directory of the focused panel
func (m *model) openGitMenu() {
	dir := m.getFocusedFilePanel().Location
	if !gitUsable(dir) || findGitRoot(dir) == "" {
		m.showNotify("Not a git repository", "There is no .git in "+remote.Label(dir)+" or its parents",
			notify.NoAction)
		return
	}
	m.gitDir = dir
	m.showNotify("Git", gitMenuText, notify.GitAction)
	m.notifyModel.SetWide()
}

// gitGoTop goes to the top directory of the repository
func (m *model) gitGoTop(dir string) {
	m.notifyModel.Close()
	if root := findGitRoot(dir); root != "" && root != filepath.Clean(dir) {
		if err := m.updateCurrentFilePanelDir(root); err != nil {
			m.showNotify("Cannot open", err.Error(), notify.NoAction)
		}
	}
}

// askGitDestructive asks for the confirmation of the discarding actions of the git dialog
func (m *model) askGitDestructive(dir, key string) {
	switch key {
	case "x":
		m.askGit(dir, "Discard changes?", "Discard all uncommitted changes of tracked files?",
			"Discarded changes", "checkout", "--", ".")
	case "X":
		m.askGit(dir, "Clean the repository?", "Delete all untracked and ignored files and directories? "+
			"This cannot be undone.", "Cleaned", "clean", "-dffx")
	}
}

// gitDiffKey closes the git dialog and shows the diff in the terminal (d) or in the diff tool (D)
func (m *model) gitDiffKey(dir, key string) tea.Cmd {
	m.notifyModel.Close()
	if key == "d" {
		return m.gitDiffTerminalCmd(dir)
	}
	return m.gitDiffCmd(dir)
}

// gitChoiceKey handles the keys of the git dialog
func (m *model) gitChoiceKey(msg string) tea.Cmd {
	dir := m.gitDir
	var cmd tea.Cmd
	switch msg {
	case "t":
		m.gitGoTop(dir)
		return nil
	case "b":
		cmd = m.gitBranchesCmd(dir)
	case "l":
		cmd = m.gitLogCmd(dir)
	case "d", "D":
		return m.gitDiffKey(dir, msg)
	case "z":
		cmd = m.gitResultCmd("Switched to the previous branch", dir, "switch", "-")
	case "B":
		m.notifyModel.Close()
		m.openGitInput(gitOp{kind: gitBranchCreate, dir: dir, title: "New branch name", confirm: "Create",
			placeholder: "name of the branch"})
		return nil
	case "c":
		cmd = m.gitPrepareCmd(dir, false, false, true)
	case "C":
		cmd = m.gitPrepareCmd(dir, false, true, false)
	case "a":
		cmd = m.gitPrepareCmd(dir, true, false, true)
	case "A":
		cmd = m.gitPrepareCmd(dir, true, true, false)
	case "p":
		m.notifyModel.Close()
		m.showNotify("Git push", "Pushing...", notify.NoAction)
		return m.gitResultCmd("Pushed", dir, "push")
	case "P":
		m.notifyModel.Close()
		m.showNotify("Git push", "Pushing...", notify.NoAction)
		return m.gitResultCmd("Pushed", dir, "push", "--force-with-lease")
	case "u":
		m.notifyModel.Close()
		m.showNotify("Git pull", "Pulling...", notify.NoAction)
		return m.gitPullCmd(dir)
	case "x", "X":
		m.notifyModel.Close()
		m.askGitDestructive(dir, msg)
		return nil
	default:
		if isCancelKey(msg) {
			m.notifyModel.Close()
		}
		return nil
	}
	m.notifyModel.Close()
	return cmd
}

// gitResultMsg is the outcome of a git command, shown to the user
type gitResultMsg struct {
	BaseMessage

	title  string
	output string
	err    error
}

func (msg gitResultMsg) ApplyToModel(m *model) tea.Cmd {
	m.invalidateGitInfo()
	m.fileModel.UpdateFilePanelsIfNeeded(true)
	title, content := msg.title, msg.output
	if msg.err != nil {
		title = "Git failed"
		if content == "" {
			content = msg.err.Error()
		}
	}
	if content == "" {
		content = "Done"
	}
	m.showNotify(title, limitGitOutput(content), notify.NoAction)
	m.notifyModel.SetWide()
	return nil
}

func limitGitOutput(s string) string {
	lines := strings.Split(s, "\n")
	if len(lines) > maxGitOutputLines {
		lines = append(lines[:maxGitOutputLines], "...")
	}
	for i, l := range lines {
		lines[i] = common.TruncateText(l, maxGitOutputWidth, "...")
	}
	return strings.Join(lines, "\n")
}

// gitResultCmd runs git in the background and reports the result
func (m *model) gitResultCmd(okTitle, dir string, args ...string) tea.Cmd {
	reqID := m.nextIoReqCnt()
	return func() tea.Msg {
		out, err := runGitCombined(dir, gitLongTimeout, args...)
		return gitResultMsg{BaseMessage: BaseMessage{reqID: reqID}, title: okTitle, output: out, err: err}
	}
}

// gitBranchesMsg carries the branches to choose from
type gitBranchesMsg struct {
	BaseMessage

	dir      string
	branches []gitBranch
	err      error
}

func (msg gitBranchesMsg) ApplyToModel(m *model) tea.Cmd {
	if msg.err != nil {
		m.showNotify("Git failed", limitGitOutput(msg.err.Error()), notify.NoAction)
		return nil
	}
	m.gitDir = msg.dir
	m.gitBranches = msg.branches
	m.gitBranchFilter = ""
	m.gitBranchSearching = false
	m.pickerPurpose = pickBranch
	m.showGitBranches(true)
	return nil
}

// showGitBranches lists the branches that match the typed filter. The cursor goes to the current branch
// when asked to, or to the first match.
func (m *model) showGitBranches(toCurrent bool) {
	var items, details, allNames, allDetails []string
	cursor := 0
	filter := strings.ToLower(m.gitBranchFilter)
	for _, b := range m.gitBranches {
		detail := ""
		switch {
		case b.current:
			detail = "current"
		case b.remote:
			detail = "remote"
		}
		allNames, allDetails = append(allNames, b.name), append(allDetails, detail)
		if !strings.Contains(strings.ToLower(b.name), filter) {
			continue
		}
		if b.current && toCurrent {
			cursor = len(items)
		}
		items, details = append(items, b.name), append(details, detail)
	}
	// The size is taken from the whole list so that the dialog does not change while searching
	m.editorPicker.Open("Switch branch", allNames)
	m.editorPicker.SetColumns(make([]string, len(allNames)), allDetails)
	width := m.editorPicker.Width
	m.editorPicker.Items = items
	m.editorPicker.SetColumns(make([]string, len(items)), details)
	m.editorPicker.Width = width
	m.editorPicker.Height++
	m.editorPicker.SearchOn, m.editorPicker.SearchText = true, m.gitBranchFilter
	m.editorPicker.Searching = m.gitBranchSearching
	m.editorPicker.Cursor = cursor
}

// gitBranchFilterKey edits the search text of the branch picker. It reports whether the key was used.
func (m *model) gitBranchFilterKey(msg string) bool {
	switch {
	case !m.gitBranchSearching && msg == "/":
		m.gitBranchSearching = true
	case m.gitBranchSearching && (slices.Contains(common.Hotkeys.CancelTyping, msg) ||
		slices.Contains(common.Hotkeys.Confirm, msg)):
		m.gitBranchSearching = false
	case !m.gitBranchSearching:
		return false
	case msg == "backspace":
		runes := []rune(m.gitBranchFilter)
		if len(runes) == 0 {
			return true
		}
		m.gitBranchFilter = string(runes[:len(runes)-1])
	case utf8.RuneCountInString(msg) == 1 && msg != " " && !slices.Contains(common.Hotkeys.Confirm, msg):
		m.gitBranchFilter += msg
	default:
		return false
	}
	m.showGitBranches(false)
	return true
}

func (m *model) gitBranchesCmd(dir string) tea.Cmd {
	reqID := m.nextIoReqCnt()
	return func() tea.Msg {
		out, err := runGit(dir, "for-each-ref", "--format=%(refname)\t%(HEAD)",
			"refs/heads", "refs/remotes")
		msg := gitBranchesMsg{BaseMessage: BaseMessage{reqID: reqID}, dir: dir, err: err}
		if err == nil {
			msg.branches = parseGitBranches(out)
		}
		return msg
	}
}

// parseGitBranches lists the local branches, then the remote ones that have no local branch
func parseGitBranches(out string) []gitBranch {
	var local, remoteOnes []gitBranch
	names := map[string]bool{}
	for _, l := range strings.Split(out, "\n") {
		ref, head, _ := strings.Cut(l, "\t")
		switch {
		case strings.HasPrefix(ref, "refs/heads/"):
			name := strings.TrimPrefix(ref, "refs/heads/")
			names[name] = true
			local = append(local, gitBranch{name: name, current: head == "*"})
		case strings.HasPrefix(ref, "refs/remotes/"):
			name := strings.TrimPrefix(ref, "refs/remotes/")
			if !strings.Contains(name, "/") || strings.HasSuffix(name, "/HEAD") {
				continue
			}
			remoteOnes = append(remoteOnes, gitBranch{name: name, remote: true})
		}
	}
	remoteOnes = slices.DeleteFunc(remoteOnes, func(b gitBranch) bool {
		_, short, _ := strings.Cut(b.name, "/")
		return names[short]
	})
	return append(local, remoteOnes...)
}

func (m *model) confirmGitBranch(idx int) tea.Cmd {
	if idx < 0 || idx >= len(m.editorPicker.Items) {
		return nil
	}
	name := m.editorPicker.Items[idx]
	i := slices.IndexFunc(m.gitBranches, func(b gitBranch) bool { return b.name == name })
	if i < 0 {
		return nil
	}
	b := m.gitBranches[i]
	if b.current {
		return nil
	}
	if b.remote {
		return m.gitResultCmd("Switched to "+b.name, m.gitDir, "switch", "--track", b.name)
	}
	return m.gitResultCmd("Switched to "+b.name, m.gitDir, "switch", b.name)
}

// gitPrepareMsg carries what is needed to start a commit: the staging area and the message to amend
type gitPrepareMsg struct {
	BaseMessage

	dir     string
	amend   bool
	all     bool
	staging bool
	lastMsg string
	entries []gitEntry
	err     error
}

func (msg gitPrepareMsg) ApplyToModel(m *model) tea.Cmd {
	if msg.err != nil {
		m.showNotify("Git failed", limitGitOutput(msg.err.Error()), notify.NoAction)
		return nil
	}
	if !msg.staging {
		m.openGitInput(commitOp(msg.dir, msg.amend, msg.all, msg.lastMsg))
		return nil
	}
	if len(msg.entries) == 0 && !msg.amend {
		m.editorPicker.Close()
		m.showNotify("Nothing to commit", "The working tree is clean", notify.NoAction)
		return nil
	}
	m.gitStaging = &gitStaging{dir: msg.dir, amend: msg.amend, lastMsg: msg.lastMsg, entries: msg.entries}
	m.showGitStaging()
	return nil
}

func commitOp(dir string, amend, all bool, lastMsg string) gitOp {
	op := gitOp{kind: gitCommit, dir: dir, all: all, amend: amend, title: "Commit message", confirm: "Commit",
		placeholder: "commit message"}
	if amend {
		op.title = "Amend: commit message"
		op.confirm = "Amend"
		op.prefill = lastMsg
	}
	return op
}

// gitPrepareCmd reads the staging area (if staging) and the message to amend (if amend) in the background
func (m *model) gitPrepareCmd(dir string, amend, all, staging bool) tea.Cmd {
	reqID := m.nextIoReqCnt()
	return func() tea.Msg {
		msg := gitPrepareMsg{BaseMessage: BaseMessage{reqID: reqID}, dir: dir, amend: amend, all: all,
			staging: staging}
		if amend {
			out, err := runGit(dir, "log", "-1", "--format=%s")
			if err != nil {
				msg.err = errors.New("there is no commit to amend")
				return msg
			}
			msg.lastMsg = out
		}
		if staging {
			msg.entries, msg.err = gitStatusEntries(dir)
		}
		return msg
	}
}

func gitStatusEntries(dir string) ([]gitEntry, error) {
	out, err := runGit(dir, "status", "--porcelain=v1", "-z")
	if err != nil {
		return nil, errors.New(out)
	}
	return parseGitEntries(out), nil
}

// showGitStaging lists the changed files with their staged state in the picker, keeping the cursor
func (m *model) showGitStaging() {
	st := m.gitStaging
	cursor := 0
	if m.editorPicker.IsOpen() && m.pickerPurpose == pickStage {
		cursor = m.editorPicker.Cursor
	}
	items := make([]string, len(st.entries))
	details := make([]string, len(st.entries))
	for i, e := range st.entries {
		items[i] = e.path
		details[i] = e.detail()
	}
	title := "Staging area: space toggle, a all, n none, " + common.Hotkeys.Confirm[0] + " continue"
	m.pickerPurpose = pickStage
	m.editorPicker.Open(title, items)
	m.editorPicker.SetColumns(make([]string, len(items)), details)
	m.editorPicker.Width = max(m.editorPicker.Width, len([]rune(title))+common.BorderPadding+common.InnerPadding)
	m.editorPicker.Cursor = max(0, min(cursor, len(items)-1))
}

// gitStagingKey toggles the file under the cursor with space, stages everything with a and unstages everything with n
func (m *model) gitStagingKey(msg string) tea.Cmd {
	st := m.gitStaging
	idx := m.editorPicker.Cursor
	if st == nil {
		return nil
	}
	var paths []string
	add := true
	switch {
	case isSpaceKey(msg):
		if idx < 0 || idx >= len(st.entries) {
			return nil
		}
		e := st.entries[idx]
		paths, add = []string{e.path}, !e.staged() || e.unstaged()
	case msg == "a":
		paths = []string{"."}
	case msg == "n":
		paths, add = []string{"."}, false
	default:
		return nil
	}
	dir, amend, lastMsg := st.dir, st.amend, st.lastMsg
	reqID := m.nextIoReqCnt()
	return func() tea.Msg {
		var out string
		var err error
		if add {
			out, err = runGit(dir, append([]string{"add", "-A", "--"}, paths...)...)
		} else if out, err = runGit(dir, append([]string{"restore", "--staged", "--"}, paths...)...); err != nil {
			// A repository without commits has no HEAD to restore from
			out, err = runGit(dir, append([]string{"rm", "--cached", "-r", "-q", "--"}, paths...)...)
		}
		msg := gitPrepareMsg{BaseMessage: BaseMessage{reqID: reqID}, dir: dir, amend: amend, staging: true,
			lastMsg: lastMsg}
		if err != nil {
			msg.err = errors.New(out)
			return msg
		}
		msg.entries, msg.err = gitStatusEntries(dir)
		return msg
	}
}

// confirmGitStaging continues to the commit message, if something is staged or a commit is amended
func (m *model) confirmGitStaging() tea.Cmd {
	st := m.gitStaging
	if st == nil {
		m.editorPicker.Close()
		return nil
	}
	if !st.amend && !slices.ContainsFunc(st.entries, gitEntry.staged) {
		m.editorPicker.Title = "Nothing staged yet, add files with space"
		return nil
	}
	m.editorPicker.Close()
	m.openGitInput(commitOp(st.dir, st.amend, false, st.lastMsg))
	return nil
}

// openGitInput asks for the text of a git operation: a branch name or a commit message
func (m *model) openGitInput(op gitOp) {
	m.typingModal.location = op.dir
	m.typingModal.pinLocation = ""
	m.typingModal.md5Sources = nil
	m.typingModal.git = &op
	m.typingModal.open = true
	m.typingModal.err = ""
	m.typingModal.nameSelected = false
	m.typingModal.textInput = common.GenerateNewFileTextInput()
	m.typingModal.textInput.Placeholder = op.placeholder
	m.typingModal.textInput.SetValue(op.prefill)
	m.typingModal.textInput.SetCursor(len([]rune(op.prefill)))
	m.firstTextInput = true
}

// confirmGitInput runs the git operation with the typed text
func (m *model) confirmGitInput() tea.Cmd {
	op := m.typingModal.git
	val := strings.TrimSpace(m.typingModal.textInput.Value())
	if op.kind == gitBranchCreate {
		if val == "" {
			m.typingModal.err = "Name required"
			return nil
		}
		if _, err := runGit(op.dir, "check-ref-format", "--branch", val); err != nil {
			m.typingModal.err = "Invalid branch name"
			return nil
		}
		m.cancelTypingModal()
		return m.gitResultCmd("Created branch "+val, op.dir, "switch", "-c", val)
	}
	args := []string{"commit"}
	if op.all {
		args = append(args, "-a")
	}
	if op.amend {
		args = append(args, "--amend")
	}
	switch {
	case op.amend && val == op.prefill:
		args = append(args, "--no-edit")
	case val == "":
		m.typingModal.err = "Message required"
		return nil
	default:
		args = append(args, "-m", val)
	}
	m.cancelTypingModal()
	m.showNotify("Git commit", "Committing...", notify.NoAction)
	return m.gitResultCmd("Committed", op.dir, args...)
}

// gitPending is a destructive git command that waits for the confirmation
type gitPending struct {
	dir     string
	okTitle string
	args    []string
}

// askGit asks for the confirmation to run git at the top directory of the repository
func (m *model) askGit(dir, title, content, okTitle string, args ...string) {
	root := findGitRoot(dir)
	if root == "" {
		return
	}
	m.pendingGit = &gitPending{dir: root, okTitle: okTitle, args: args}
	m.notifyModel = notify.New(true, title, content, notify.GitConfirmAction)
}

func (m *model) confirmGitPending() tea.Cmd {
	p := m.pendingGit
	m.pendingGit = nil
	if p == nil {
		return nil
	}
	return m.gitResultCmd(p.okTitle, p.dir, p.args...)
}

// gitPullCmd pulls, unless tracked files have uncommitted changes
func (m *model) gitPullCmd(dir string) tea.Cmd {
	return m.gitCleanTreeCmd("Pulled", dir, gitLongTimeout, "pull", "--no-edit")
}

// gitCleanTreeCmd runs git in the background, unless tracked files have uncommitted changes
func (m *model) gitCleanTreeCmd(title, dir string, timeout time.Duration, args ...string) tea.Cmd {
	reqID := m.nextIoReqCnt()
	return func() tea.Msg {
		msg := gitResultMsg{BaseMessage: BaseMessage{reqID: reqID}, title: title}
		out, err := runGit(dir, "status", "--porcelain=v1", "--untracked-files=no")
		switch {
		case err != nil:
			msg.output, msg.err = out, err
		case out != "":
			msg.err = errors.New("there are uncommitted changes, commit or discard them first")
		default:
			msg.output, msg.err = runGitCombined(dir, timeout, args...)
		}
		return msg
	}
}

// gitLogItem is an item of the log
type gitLogItem struct {
	hash    string
	line    string
	details []string
}

const (
	gitHeaderLines = 4
	gitLogLimit    = 500
	gitLogMinWide  = 60
	gitLogMaxWide  = 150
	gitFieldSep    = "\x1f"
	gitRecordSep   = "\x1e"
)

// parseGitLog reads "git log" records: hash, short hash, author, date, refs, subject and full message
func parseGitLog(out string) []gitLogItem {
	var commits []gitLogItem
	for rec := range strings.SplitSeq(out, gitRecordSep) {
		rec = strings.TrimLeft(rec, "\n")
		f := strings.Split(rec, gitFieldSep)
		if len(f) < 7 { //nolint:mnd // fields of the format
			continue
		}
		details := []string{"commit " + f[0], "Author: " + f[2], "Date:   " + f[3]}
		if f[4] != "" {
			details = append(details, "Refs:   "+f[4])
		}
		details = append(details, "")
		details = append(details, strings.Split(strings.TrimSpace(f[6]), "\n")...)
		commits = append(commits, gitLogItem{hash: f[0], line: f[1] + " " + f[5], details: details})
	}
	return commits
}

type gitLogMsg struct {
	BaseMessage

	dir     string
	commits []gitLogItem
	err     error
}

func (msg gitLogMsg) ApplyToModel(m *model) tea.Cmd {
	if msg.err != nil {
		m.showNotify("Git failed", limitGitOutput(msg.err.Error()), notify.NoAction)
		return nil
	}
	if len(msg.commits) == 0 {
		m.showNotify("Git log", "There are no commits yet", notify.NoAction)
		return nil
	}
	m.gitDir = msg.dir
	m.gitLog = msg.commits
	items := make([]string, len(msg.commits))
	side := make([][]string, len(msg.commits))
	for i, c := range msg.commits {
		items[i], side[i] = c.line, colorGitDetails(c.details)
	}
	m.pickerPurpose = pickLog
	m.editorPicker.Open("Git log (enter checks out the commit)", items)
	m.editorPicker.SetSplit(side, min(max(m.fullWidth-common.BorderPadding, gitLogMinWide), gitLogMaxWide))
	return nil
}

func (m *model) gitLogCmd(dir string) tea.Cmd {
	reqID := m.nextIoReqCnt()
	return func() tea.Msg {
		format := "--format=%H%x1f%h%x1f%an <%ae>%x1f%ad%x1f%D%x1f%s%x1f%B%x1e"
		out, err := runGit(dir, "log", "-n", strconv.Itoa(gitLogLimit), "--date=iso", format)
		msg := gitLogMsg{BaseMessage: BaseMessage{reqID: reqID}, dir: dir}
		if err != nil {
			msg.err = errors.New(out)
			return msg
		}
		msg.commits = parseGitLog(out)
		return msg
	}
}

// confirmGitLog checks out the commit, unless there are uncommitted changes
func (m *model) confirmGitLog(idx int) tea.Cmd {
	if idx < 0 || idx >= len(m.gitLog) {
		return nil
	}
	c := m.gitLog[idx]
	return m.gitCleanTreeCmd("Checked out "+c.line, m.gitDir, gitQuickTimeout, "checkout", c.hash)
}

// colorGitDetails colors the lines of a commit: the header fields, the refs and the subject of the message
func colorGitDetails(lines []string) []string {
	base := common.ModalStyle
	label := base.Faint(true)
	if c := common.DimmedColor(common.ModalFGColor, common.ModalBGColor); c != nil {
		label = base.Foreground(c)
	}
	fields := map[string]string{"Author": gitColorUntracked, "Date": gitColorConflict, "Refs": gitColorStaged}
	colored := make([]string, len(lines))
	subject := true
	for i, l := range lines {
		k, v, isField := strings.Cut(l, ":")
		switch {
		case i == 0:
			key, value, _ := strings.Cut(l, " ")
			colored[i] = label.Render(key+" ") + base.Foreground(lipgloss.Color(gitColorModified)).Render(value)
		case isField && i < gitHeaderLines+1 && fields[k] != "":
			colored[i] = label.Render(k+":") + base.Foreground(lipgloss.Color(fields[k])).Render(v)
		case l == "":
			colored[i] = ""
		case subject:
			colored[i] = base.Bold(true).Render(l)
			subject = false
		default:
			colored[i] = base.Render(l)
		}
	}
	return colored
}
