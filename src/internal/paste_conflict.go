package internal

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/yorukot/superfile/src/internal/archive"
	"github.com/yorukot/superfile/src/internal/remote"
	"github.com/yorukot/superfile/src/internal/ui/notify"
)

// pendingPaste is a paste that waits for answers about items that already exist at the destination
type pendingPaste struct {
	location  string
	items     []string
	cut       bool
	conflicts []string
	idx       int
	// overwrite holds the source items that replace the existing ones
	overwrite map[string]bool
	// dests holds the destination directory of items that came from an iterated directory
	dests map[string]string
	// cleanup holds iterated source directories that are removed after a move, when they end up empty
	cleanup []string
	// scopeEnds are the conflict indexes where the iterated directories end, innermost last
	scopeEnds []int
	reqID     int
}

// pasteOptions are the answers of the conflict dialog that the paste needs
type pasteOptions struct {
	overwrite map[string]bool
	dests     map[string]string
	cleanup   []string
}

func (p *pendingPaste) options() *pasteOptions {
	return &pasteOptions{overwrite: p.overwrite, dests: p.dests, cleanup: p.cleanup}
}

func (o *pasteOptions) destDir(src, location string) string {
	if o != nil {
		if d, ok := o.dests[src]; ok {
			return d
		}
	}
	return location
}

func (o *pasteOptions) overwrites(src string) bool {
	return o != nil && o.overwrite[src]
}

func isDirPath(p string) bool {
	info, err := statPath(p)
	return err == nil && info.IsDir()
}

func readDirNames(p string) ([]string, error) {
	var entries []os.DirEntry
	var err error
	if remote.IsPath(p) {
		entries, err = remote.ReadDir(p)
	} else {
		entries, err = os.ReadDir(p)
	}
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names, nil
}

func (o *pasteOptions) removeEmptyDirs() {
	if o == nil {
		return
	}
	for _, dir := range slices.Backward(o.cleanup) {
		removeDirIfEmpty(dir)
	}
}

func removeDirIfEmpty(p string) {
	if names, err := readDirNames(p); err != nil || len(names) > 0 {
		return
	}
	if remote.IsPath(p) {
		_ = remote.RemoveAny(p)
		return
	}
	_ = os.Remove(p)
}

// iterateConflict replaces the conflicting directory with its children, so that each one is answered separately
func (p *pendingPaste) iterateConflict() bool {
	src := p.conflicts[p.idx]
	dstDir := filepath.Join(p.destDirOf(src), filepath.Base(src))
	names, err := readDirNames(src)
	if err != nil {
		return false
	}
	children := make([]string, 0, len(names))
	for _, n := range names {
		children = append(children, filepath.Join(src, n))
		p.dests[children[len(children)-1]] = dstDir
	}
	var childConflicts []string
	for _, c := range children {
		childConflicts = append(childConflicts, findPasteConflicts(dstDir, []string{c})...)
	}
	items := make([]string, 0, len(p.items)+len(children))
	for _, it := range p.items {
		if it == src {
			items = append(items, children...)
			continue
		}
		items = append(items, it)
	}
	p.items = items
	if p.cut {
		p.cleanup = append(p.cleanup, src)
	}
	delta := len(childConflicts) - 1
	for i := range p.scopeEnds {
		p.scopeEnds[i] += delta
	}
	if len(childConflicts) > 0 {
		p.scopeEnds = append(p.scopeEnds, p.idx+len(childConflicts))
	}
	merged := slices.Concat(p.conflicts[:p.idx], childConflicts, p.conflicts[p.idx+1:])
	p.conflicts = merged
	return true
}

// scopeEnd is the end of the conflicts that All and None apply to
func (p *pendingPaste) scopeEnd() int {
	if n := len(p.scopeEnds); n > 0 {
		return p.scopeEnds[n-1]
	}
	return len(p.conflicts)
}

func (p *pendingPaste) destDirOf(src string) string {
	if d, ok := p.dests[src]; ok {
		return d
	}
	return p.location
}

// pasteConflictMsg opens the overwrite dialog
type pasteConflictMsg struct {
	BaseMessage

	pending *pendingPaste
}

func (msg pasteConflictMsg) ApplyToModel(m *model) tea.Cmd {
	m.pendingPaste = msg.pending
	m.askPasteConflict()
	return nil
}

// findPasteConflicts returns the source items that already exist in the destination.
// Items answered with no get a numbered name, as before.
func findPasteConflicts(location string, items []string) []string {
	if archive.IsLocation(location) {
		return nil
	}
	var conflicts []string
	for _, src := range items {
		if archive.Contains(src) {
			continue
		}
		dst := filepath.Join(location, filepath.Base(src))
		if _, err := statPath(dst); err != nil || isSelfOrParent(dst, src) {
			continue
		}
		conflicts = append(conflicts, src)
	}
	return conflicts
}

// isSelfOrParent tells if replacing dst would destroy src
func isSelfOrParent(dst, src string) bool {
	dst, src = filepath.Clean(dst), filepath.Clean(src)
	return dst == src || strings.HasPrefix(src, dst+string(filepath.Separator))
}

func removeForOverwrite(dst string) error {
	if remote.IsPath(dst) {
		return remote.RemoveAny(dst)
	}
	return os.RemoveAll(dst)
}

func (m *model) askPasteConflict() {
	p := m.pendingPaste
	name := filepath.Base(p.conflicts[p.idx])
	action := notify.OverwriteAction
	if p.canIterate() {
		action = notify.OverwriteDirAction
	}
	m.showNotify("Overwrite existing item?",
		name+"\n("+strconv.Itoa(p.idx+1)+" of "+strconv.Itoa(len(p.conflicts))+")",
		action)
}

// canIterate tells if the current conflict is a directory that replaces a directory
func (p *pendingPaste) canIterate() bool {
	src := p.conflicts[p.idx]
	if archive.Contains(src) {
		return false
	}
	return isDirPath(src) && isDirPath(filepath.Join(p.destDirOf(src), filepath.Base(src)))
}

// overwriteChoiceKey handles the keys of the overwrite dialog
func (m *model) overwriteChoiceKey(msg string) tea.Cmd {
	p := m.pendingPaste
	if p == nil {
		m.notifyModel.Close()
		return nil
	}
	switch {
	case msg == "y":
		p.overwrite[p.conflicts[p.idx]] = true
		p.idx++
	case msg == "Y":
		for _, c := range p.conflicts[p.idx:p.scopeEnd()] {
			p.overwrite[c] = true
		}
		p.idx = p.scopeEnd()
	case msg == "n":
		p.idx++
	case msg == "N":
		p.idx = p.scopeEnd()
	case msg == "i":
		if !p.canIterate() || !p.iterateConflict() {
			return nil
		}
	case msg == "c" || isCancelKey(msg):
		m.notifyModel.Close()
		m.pendingPaste = nil
		return nil
	default:
		return nil
	}
	for n := len(p.scopeEnds); n > 0 && p.idx >= p.scopeEnds[n-1]; n-- {
		p.scopeEnds = p.scopeEnds[:n-1]
	}
	if p.idx < len(p.conflicts) {
		m.askPasteConflict()
		return nil
	}
	m.notifyModel.Close()
	m.pendingPaste = nil
	return func() tea.Msg {
		return m.executePasteOperation(&m.processBarModel, p.location, p.items, p.cut, p.reqID, p.options())
	}
}
