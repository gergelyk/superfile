package sortmodel

import "slices"

func (m *Model) IsOpen() bool {
	return m.open
}

func (m *Model) Open(curSortKind SortKind) {
	m.Cursor = max(slices.Index(sortMenuOrder, curSortKind), 0)
	m.open = true
}

func (m *Model) Close() {
	m.open = false
	m.Cursor = 0
}

// SelectNumber moves the cursor to the option with the number n (from 0). It reports whether n is valid.
func (m *Model) SelectNumber(n int) bool {
	if n < 0 || n >= len(sortMenuOrder) {
		return false
	}
	m.Cursor = n
	return true
}

func (m *Model) GetSelectedKind() SortKind {
	return sortMenuOrder[m.Cursor]
}
