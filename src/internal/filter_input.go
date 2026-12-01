package internal

import (
	"github.com/yorukot/superfile/src/internal/common"
	"github.com/yorukot/superfile/src/internal/ui/filepanel"
)

// openFilterInput asks for the filter of the focused panel
func (m *model) openFilterInput() {
	panel := m.getFocusedFilePanel()
	m.typingModal.location = panel.Location
	m.typingModal.pinLocation = ""
	m.typingModal.md5Sources = nil
	m.typingModal.git = nil
	m.typingModal.filter = true
	m.typingModal.open = true
	m.typingModal.err = ""
	m.typingModal.nameSelected = false
	m.typingModal.textInput = common.GenerateNewFileTextInput()
	m.typingModal.textInput.Placeholder = "*.go|*.md"
	m.typingModal.textInput.SetValue(panel.Filter)
	m.typingModal.textInput.SetCursor(len([]rune(panel.Filter)))
	m.firstTextInput = true
}

// confirmFilterInput applies the typed filter to the focused panel, an empty one removes it
func (m *model) confirmFilterInput() {
	val := m.typingModal.textInput.Value()
	if _, err := filepanel.ParseFilter(val); err != nil {
		m.typingModal.err = err.Error()
		return
	}
	m.cancelTypingModal()
	m.getFocusedFilePanel().SetFilter(val)
	m.fileModel.UpdateFilePanelsIfNeeded(true)
}
