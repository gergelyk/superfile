package filepreview

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestWrapForTmux(t *testing.T) {
	t.Setenv("TMUX", "/tmp/tmux-1/default,1,0")
	assert.Equal(t, "\x1bPtmux;\x1b\x1b_Ga=d\x1b\x1b\\\x1b\\\x1bPtmux;\x1b\x1b[c\x1b\\",
		wrapForTmux("\x1b_Ga=d\x1b\\\x1b[c"))
	t.Setenv("TMUX", "")
	assert.Equal(t, "\x1b_Ga=d\x1b\\", wrapForTmux("\x1b_Ga=d\x1b\\"))
}

func TestWrapForTmuxSplitsLongData(t *testing.T) {
	t.Setenv("TMUX", "/tmp/tmux-1/default,1,0")
	data := strings.Repeat("a", tmuxChunkSize*2+10)
	out := wrapForTmux("\x1bPq" + data + "\x1b\\")
	assert.Greater(t, strings.Count(out, "\x1bPtmux;"), 2)
	for _, env := range strings.Split(out, "\x1bPtmux;")[1:] {
		assert.LessOrEqual(t, len(env), 2*tmuxChunkSize+4)
	}
}
