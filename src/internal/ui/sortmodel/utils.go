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

func (m *Model) GetSelectedKind() SortKind {
	return sortMenuOrder[m.Cursor]
}
