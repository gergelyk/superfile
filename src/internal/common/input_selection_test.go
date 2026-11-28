package common

import (
	"testing"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
)

func TestInputSelection(t *testing.T) {
	in := textinput.New()
	in.Focus()
	in.SetValue("hello")

	var sel InputSelection
	sel.SelectAll(&in)
	assert.True(t, sel.Active)

	// Typing replaces the selected text
	assert.False(t, sel.HandleKey(&in, tea.KeyPressMsg{Code: 'x', Text: "x"}))
	assert.False(t, sel.Active)
	assert.Empty(t, in.Value())

	// Cursor keys only drop the selection
	in.SetValue("abc")
	sel.SelectAll(&in)
	assert.True(t, sel.HandleKey(&in, tea.KeyPressMsg{Code: tea.KeyLeft}))
	assert.False(t, sel.Active)
	assert.Equal(t, "abc", in.Value())

	// Nothing to select in an empty input
	in.SetValue("")
	sel.SelectAll(&in)
	assert.False(t, sel.Active)
}
