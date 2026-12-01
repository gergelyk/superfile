package sortmodel

import "github.com/charmbracelet/lipgloss"

// optionsWidth fits the longest option, the cursor and the borders
func optionsWidth() int {
	longest := 0
	for _, option := range SortOptionsStr {
		longest = max(longest, lipgloss.Width(option))
	}
	return longest + sortOptionsWidthPadding
}

func New() Model {
	return Model{
		Height: sortOptionsDefaultHeight,
		Width:  optionsWidth(),
		Cursor: 0,
		open:   false,
	}
}
