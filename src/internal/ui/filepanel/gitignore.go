package filepanel

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"slices"
	"time"

	"github.com/yorukot/superfile/src/internal/archive"
	"github.com/yorukot/superfile/src/internal/remote"
)

const gitIgnoreTimeout = 5 * time.Second

// ignoredNames returns which of the entries of the directory are ignored by git
func ignoredNames(dir string, entries []os.DirEntry) map[string]bool {
	if remote.IsPath(dir) || archive.IsLocation(dir) || len(entries) == 0 {
		return nil
	}
	var input bytes.Buffer
	for _, e := range entries {
		input.WriteString(e.Name())
		input.WriteByte(0)
	}
	ctx, cancel := context.WithTimeout(context.Background(), gitIgnoreTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "check-ignore", "-z", "--stdin")
	cmd.Dir = dir
	cmd.Stdin = &input
	// Exit status 1 means that nothing is ignored, other failures (not a repository) mark nothing
	out, _ := cmd.Output()
	ignored := map[string]bool{}
	for _, name := range bytes.Split(out, []byte{0}) {
		if len(name) > 0 {
			ignored[string(name)] = true
		}
	}
	return ignored
}

// applyGitIgnore drops the entries that git ignores when the panel hides them. When it shows them
// dimmed, the names of the ignored ones are returned.
func (m *Model) applyGitIgnore(entries []os.DirEntry) ([]os.DirEntry, map[string]bool) {
	if m.IgnoredMode == IgnoredVisible {
		return entries, nil
	}
	ignored := ignoredNames(m.Location, entries)
	if len(ignored) == 0 {
		return entries, nil
	}
	if m.IgnoredMode == IgnoredHidden {
		return slices.DeleteFunc(entries, func(e os.DirEntry) bool { return ignored[e.Name()] }), nil
	}
	return entries, ignored
}

// markIgnored flags the elements whose names are in the set
func markIgnored(elements []Element, ignored map[string]bool) {
	if len(ignored) == 0 {
		return
	}
	for i := range elements {
		elements[i].Ignored = ignored[elements[i].Name]
	}
}

// NextIgnoredMode cycles the items of git ignore between visible, dimmed and hidden
func (m *Model) NextIgnoredMode() {
	m.IgnoredMode = (m.IgnoredMode + 1) % (IgnoredHidden + 1)
}
