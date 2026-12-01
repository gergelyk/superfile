package prompt

import "charm.land/bubbles/v2/textinput"

// No need to name it as PromptModel. It will me imported as prompt.Model
type Model struct {

	// Configuration
	headline       string
	commands       []promptCommand
	closeOnSuccess bool

	// State
	open      bool
	textInput textinput.Model
	resultMsg string

	// Whether the user intended action was successful
	actionSuccess bool

	// Dimensions - Exported, since model will be dynamically adjusting them
	width int
	// Height is dynamically adjusted based on content
	maxHeight int
}

// This is only used to render suggestions
// Should not be exported
type promptCommand struct {
	command     string
	usage       string
	description string
}
