package internal

import "strings"

// shiftedDigits are the keys of the digits 0-9 with shift, on a US keyboard
const shiftedDigits = ")!@#$%^&*("

// panelNumberKey handles the keys that address a file panel by its number: N goes to the panel and
// shift+N asks whether to move or copy the items there. The panels are numbered 1-9 and 0 is the tenth one. It returns false for any other key.
func (m *model) panelNumberKey(msg string) bool {
	digit, action, ok := parsePanelNumberKey(msg)
	if !ok {
		return false
	}
	index := (digit + panelKeyCount - 1) % panelKeyCount
	switch action {
	case panelGo:
		m.fileModel.FocusPanel(index)
	case panelMove:
		m.askTransferChoice(index)
	}
	return true
}

const panelKeyCount = 10

type panelKeyAction int

const (
	panelGo panelKeyAction = iota
	panelMove
)

func parsePanelNumberKey(msg string) (int, panelKeyAction, bool) {
	if len(msg) == 1 {
		if msg[0] >= '0' && msg[0] <= '9' {
			return int(msg[0] - '0'), panelGo, true
		}
		if i := strings.Index(shiftedDigits, msg); i >= 0 {
			return i, panelMove, true
		}
		return 0, panelGo, false
	}
	if rest, found := strings.CutPrefix(msg, "shift+"); found && len(rest) == 1 && rest[0] >= '0' && rest[0] <= '9' {
		return int(rest[0] - '0'), panelMove, true
	}
	return 0, panelGo, false
}
