package common

import (
	tea "charm.land/bubbletea/v2"

	"charm.land/bubbles/v2/textinput"
)

// InputSelection is the "text is selected" state of a text input. While it is active, the first
// n runes of the input are highlighted, typing replaces them and the cursor keys drop the selection.
// All text inputs that get focus with some text in them select the text this way.
type InputSelection struct {
	Active bool
	End    int
}

// SelectAll selects the whole text of the input, if there is any
func (s *InputSelection) SelectAll(in *textinput.Model) {
	n := len([]rune(in.Value()))
	s.Active = n > 0
	s.End = n
	in.SetCursor(n)
}

// HandleKey applies the selection semantics to the message. It returns true if the message
// is fully handled and must not be passed to the input.
func (s *InputSelection) HandleKey(in *textinput.Model, msg tea.Msg) bool {
	return HandleSelectionKey(in, &s.Active, s.End, msg)
}

// View draws the input, with the selected text highlighted. The cursor is not shown then.
func (s *InputSelection) View(in textinput.Model) string {
	if !s.Active || !in.Focused() {
		return ViewInput(in)
	}
	runes := []rune(in.Value())
	end := min(s.End, len(runes))
	return in.Prompt + RenameSelectionStyle.Render(string(runes[:end])) + ModalStyle.Render(string(runes[end:]))
}

// HandleSelectionKey handles the keys while the text of the input is selected up to selectEnd.
// It returns true if the key is fully handled and must not be passed to the input.
func HandleSelectionKey(input *textinput.Model, selected *bool, selectEnd int, msg tea.Msg) bool {
	if !*selected {
		return false
	}
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return false
	}
	runes := []rune(input.Value())
	end := min(selectEnd, len(runes))
	removeSelection := func() {
		input.SetValue(string(runes[end:]))
		input.SetCursor(0)
	}
	switch key.String() {
	case keyCopy:
		writeClipboard(string(runes[:end]))
		return true
	case keyCut:
		writeClipboard(string(runes[:end]))
		removeSelection()
	case keyPaste:
		// The pasted text replaces the selection
		removeSelection()
		*selected = false
		return false
	case "backspace", "delete":
		removeSelection()
	case "left", "home", keyCtrlLeft, keyAltLeft:
		input.SetCursor(0)
	case "right", "end", keyCtrlRight, keyAltRight:
		input.SetCursor(end)
	case "shift+left", "shift+right", "shift+home", "shift+end",
		"ctrl+shift+left", "ctrl+shift+right", "alt+shift+left", "alt+shift+right":
		// The range selection takes over, starting at the cursor
		*selected = false
		return false
	default:
		if key.Text != "" {
			removeSelection()
			*selected = false
		}
		return false
	}
	*selected = false
	return true
}
