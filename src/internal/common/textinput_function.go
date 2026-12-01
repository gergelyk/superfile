package common

import (
	"log/slog"
	"unicode"

	"github.com/atotto/clipboard"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
)

// writeClipboard puts the text into the system clipboard
func writeClipboard(text string) {
	if err := clipboard.WriteAll(text); err != nil {
		slog.Error("Error writing to the system clipboard", "error", err)
	}
}

const (
	keyCopy      = "ctrl+c"
	keyCut       = "ctrl+x"
	keyPaste     = "ctrl+v"
	keyAltLeft   = "alt+left"
	keyAltRight  = "alt+right"
	keyCtrlLeft  = "ctrl+left"
	keyCtrlRight = "ctrl+right"
)

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

// isWordStart reports whether a word begins at index i. Any character that is not a
// letter or digit separates words, and so does a lower case letter or digit followed by an
// upper case letter ("fooBar"), or an acronym followed by a capitalized word ("HTTPServer").
func isWordStart(runes []rune, i int) bool {
	if !isWordRune(runes[i]) {
		return false
	}
	if i == 0 || !isWordRune(runes[i-1]) {
		return true
	}
	prev, cur := runes[i-1], runes[i]
	if unicode.IsUpper(cur) && !unicode.IsUpper(prev) {
		return true
	}
	return unicode.IsUpper(prev) && unicode.IsUpper(cur) &&
		i+1 < len(runes) && unicode.IsLower(runes[i+1])
}

// wordBackwardPos returns the cursor position at the start of the previous word.
func wordBackwardPos(runes []rune, pos int) int {
	for i := min(pos, len(runes)) - 1; i >= 0; i-- {
		if isWordStart(runes, i) {
			return i
		}
	}
	return 0
}

// wordForwardPos returns the cursor position at the end of the next word.
func wordForwardPos(runes []rune, pos int) int {
	for pos < len(runes) && !isWordRune(runes[pos]) {
		pos++
	}
	if pos < len(runes) {
		pos++
	}
	for pos < len(runes) && isWordRune(runes[pos]) && !isWordStart(runes, pos) {
		pos++
	}
	return pos
}

// rangeSel is the shift+arrows selection of the text input that was updated last. Only one input
// receives keys at a time, so a single state is enough. It is dropped when the value or the
// cursor differ from what the selection left behind, for example after a focus change.
//
//nolint:gochecknoglobals // single focused input at a time
var rangeSel struct {
	active bool
	anchor int
	value  string
	cursor int
}

func rangeBounds(ti textinput.Model) (int, int, bool) {
	if !rangeSel.active || rangeSel.value != ti.Value() || rangeSel.cursor != ti.Position() ||
		rangeSel.anchor == ti.Position() {
		return 0, 0, false
	}
	return min(rangeSel.anchor, ti.Position()), max(rangeSel.anchor, ti.Position()), true
}

func keepRange(ti textinput.Model, anchor int) {
	rangeSel.active = anchor != ti.Position()
	rangeSel.anchor = anchor
	rangeSel.value = ti.Value()
	rangeSel.cursor = ti.Position()
}

// moveSelecting extends the selection with a shift + movement key. It returns false for other keys.
func moveSelecting(ti *textinput.Model, key string) bool {
	runes := []rune(ti.Value())
	pos := ti.Position()
	var target int
	switch key {
	case "shift+left":
		target = max(0, pos-1)
	case "shift+right":
		target = min(len(runes), pos+1)
	case "shift+home":
		target = 0
	case "shift+end":
		target = len(runes)
	case "ctrl+shift+left", "alt+shift+left":
		target = wordBackwardPos(runes, pos)
	case "ctrl+shift+right", "alt+shift+right":
		target = wordForwardPos(runes, pos)
	default:
		return false
	}
	anchor := pos
	if start, end, ok := rangeBounds(*ti); ok {
		anchor = start
		if pos == start {
			anchor = end
		}
	}
	ti.SetCursor(target)
	keepRange(*ti, anchor)
	return true
}

// updateRangeSelection handles the keys while a shift+arrows selection exists.
// It returns false if the key is not affected by the selection.
func updateRangeSelection(ti *textinput.Model, key tea.KeyPressMsg, start, end int) bool {
	runes := []rune(ti.Value())
	cut := func() {
		ti.SetValue(string(runes[:start]) + string(runes[end:]))
		ti.SetCursor(start)
	}
	switch key.String() {
	case keyCopy:
		writeClipboard(string(runes[start:end]))
		return true
	case keyCut:
		writeClipboard(string(runes[start:end]))
		cut()
	case "backspace", "delete":
		cut()
	case "left", "home", keyCtrlLeft, keyAltLeft:
		ti.SetCursor(start)
	case "right", "end", keyCtrlRight, keyAltRight:
		ti.SetCursor(end)
	case keyPaste:
		cut()
		rangeSel.active = false
		return false
	default:
		if key.Text != "" {
			cut()
		}
		rangeSel.active = false
		return false
	}
	rangeSel.active = false
	return true
}

// ViewInput draws the text input, with the shift+arrows selection highlighted.
func ViewInput(ti textinput.Model) string {
	start, end, ok := rangeBounds(ti)
	if !ok || !ti.Focused() {
		return ti.View()
	}
	runes := []rune(ti.Value())
	return ti.Prompt + ti.Styles().Focused.Text.Render(string(runes[:start])) +
		RenameSelectionStyle.Render(string(runes[start:end])) +
		ti.Styles().Focused.Text.Render(string(runes[end:]))
}

// UpdateTextInput updates a text input like its Update method does, except that
// ctrl/alt + left/right move the cursor by words, where punctuation also separates words,
// shift + movement keys select text and ctrl+c/x/v use the system clipboard.
func UpdateTextInput(ti textinput.Model, msg tea.Msg) (textinput.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyPressMsg); ok {
		if moveSelecting(&ti, key.String()) {
			return ti, nil
		}
		if start, end, has := rangeBounds(ti); has {
			if updateRangeSelection(&ti, key, start, end) {
				return ti, nil
			}
		}
		runes := []rune(ti.Value())
		switch key.String() {
		case keyCtrlLeft, keyAltLeft:
			ti.SetCursor(wordBackwardPos(runes, ti.Position()))
			return ti, nil
		case keyCtrlRight, keyAltRight:
			ti.SetCursor(wordForwardPos(runes, ti.Position()))
			return ti, nil
		case keyCopy:
			writeClipboard(ti.Value())
			return ti, nil
		case keyCut:
			writeClipboard(ti.Value())
			ti.SetValue("")
			return ti, nil
		case keyPaste:
			if text, err := clipboard.ReadAll(); err != nil {
				slog.Error("Error reading the system clipboard", "error", err)
			} else if text != "" {
				return ti.Update(tea.PasteMsg{Content: text})
			}
			return ti, nil
		}
	}
	return ti.Update(msg)
}
