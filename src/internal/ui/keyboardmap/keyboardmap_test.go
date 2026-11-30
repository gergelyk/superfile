package keyboardmap

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParseKey(t *testing.T) {
	tests := []struct {
		in  string
		id  string
		mod modifier
		ok  bool
	}{
		{"e", "e", modPlain, true},
		{"E", "e", modShift, true},
		{"ctrl+n", "n", modCtrl, true},
		{":", ";", modShift, true},
		{"?", "/", modShift, true},
		{"+", "=", modShift, true},
		{"shift+tab", "tab", modShift, true},
		{"ctrl+up", "up", modCtrl, true},
		{"pgdown", "pgdn", modPlain, true},
		{"f5", "f5", modPlain, true},
		{"alt+e", "", modPlain, false},
		{"", "", modPlain, false},
	}
	for _, tt := range tests {
		id, mod, ok := parseKey(tt.in)
		assert.Equal(t, tt.ok, ok, tt.in)
		if ok {
			assert.Equal(t, tt.id, id, tt.in)
			assert.Equal(t, tt.mod, mod, tt.in)
		}
	}
}

func TestRender(t *testing.T) {
	out := Render([]Binding{
		{Keys: []string{"e", "ctrl+e"}, Description: "Edit"},
		{Keys: []string{"E"}, Description: "Edit with (picker)"},
	})
	assert.Contains(t, out, `<b>Shift+E</b><span>Edit with (picker)`)
	assert.Contains(t, out, `<b>E</b><span>Edit<`)
	assert.Contains(t, out, `<b>Ctrl+E</b><span>Edit<`)
	// Only keys with actions get a popup
	assert.Equal(t, 1, strings.Count(out, `<div class="pop">`))
}
