package internal

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/yorukot/superfile/src/internal/common"
)

func TestFormatGitStatus(t *testing.T) {
	common.Config.Nerdfont = false
	out := "## main...origin/main [ahead 1, behind 2]\x00 M a.go\x00M  b.go\x00MM c.go\x00?? d\x00UU e\x00"
	assert.Equal(t, "main ↑1 ↓2 +2 ~2 ?1 !1", formatGitStatus(out))
	assert.Equal(t, "main ✓", formatGitStatus("## main\x00"))
	assert.Equal(t, "main ✓", formatGitStatus("## No commits yet on main\x00"))
	assert.Equal(t, "detached ✓", formatGitStatus("## HEAD (no branch)\x00"))
	assert.Empty(t, formatGitStatus("fatal: not a git repository"))
}

func TestParseGitEntries(t *testing.T) {
	entries := parseGitEntries("M  a.go\x00 M b c\x00R  new\x00old\x00?? d/\x00")
	assert.Equal(t, []gitEntry{
		{'M', ' ', "a.go"}, {' ', 'M', "b c"}, {'R', ' ', "new"}, {'?', '?', "d/"},
	}, entries)
	assert.Equal(t, "[x] modified", entries[0].detail())
	assert.Equal(t, "[ ] modified", entries[1].detail())
	assert.Equal(t, "[ ] untracked", entries[3].detail())
}

func TestParseGitBranches(t *testing.T) {
	out := "refs/heads/main\t*\nrefs/heads/dev\t \nrefs/remotes/origin/HEAD\t \n" +
		"refs/remotes/origin/main\t \nrefs/remotes/origin/feat\t \nrefs/remotes/origin\t "
	assert.Equal(t, []gitBranch{
		{name: "main", current: true}, {name: "dev"}, {name: "origin/feat", remote: true},
	}, parseGitBranches(out))
}

func TestGitMarks(t *testing.T) {
	entries := []gitEntry{{' ', 'M', "src/a.go"}, {'A', ' ', "src/sub/b.go"}, {'?', '?', "src/new/"}, {'M', ' ', "top"}}
	marks := gitMarks("/r", "/r/src", entries)
	assert.Equal(t, "M", marks["a.go"].Char)
	assert.Equal(t, "*", marks["sub"].Char)
	assert.Equal(t, "?", marks["new"].Char)
	assert.NotContains(t, marks, "top")
}

func TestParseGitLog(t *testing.T) {
	out := "h1\x1fh1s\x1fA <a@b>\x1f2026-01-01\x1fHEAD -> main\x1fsubj\x1fsubj\n\nbody\n\x1e\nh2\x1fh2s\x1fB <b@c>\x1fd\x1f\x1fs2\x1fs2\n\x1e"
	commits := parseGitLog(out)
	assert.Len(t, commits, 2)
	assert.Equal(t, "h1s subj", commits[0].line)
	assert.Contains(t, commits[0].details, "Refs:   HEAD -> main")
	assert.Contains(t, commits[0].details, "body")
	assert.Equal(t, "h2", commits[1].hash)
}
