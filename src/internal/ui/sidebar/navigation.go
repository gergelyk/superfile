package sidebar

import (
	"slices"

	"github.com/yorukot/superfile/src/internal/common"
	"github.com/yorukot/superfile/src/pkg/utils"
)

// The bookmarks are shown in two columns
const (
	// columnLocal has the home directories and the pinned local directories
	columnLocal = iota
	// columnOther has the remote locations, the docker containers and the disks
	columnOther
	columnCount
)

// column tells which column of the dialog the directory (or the divider of its section) is in
func (d directory) column() int {
	switch {
	case d == homeDividerDir, d == pinnedDividerDir:
		return columnLocal
	case d.isDivider():
		return columnOther
	case d.Section == utils.SidebarSectionHome, d.Section == utils.SidebarSectionPinned:
		return columnLocal
	}
	return columnOther
}

// columnEntries returns the indexes of the directories (and dividers) that are in the column
func (s *Model) columnEntries(col int) []int {
	var idx []int
	for i := range s.directories {
		if s.directories[i].column() == col {
			idx = append(idx, i)
		}
	}
	return idx
}

// selectable returns the indexes of the directories of the column that the cursor can be on
func (s *Model) selectable(col int) []int {
	return slices.DeleteFunc(s.columnEntries(col), func(i int) bool { return s.directories[i].isDivider() })
}

// cursorColumn is the column that the cursor is in
func (s *Model) cursorColumn() int {
	if s.cursor < 0 || s.cursor >= len(s.directories) {
		return columnLocal
	}
	return s.directories[s.cursor].column()
}

// entryHeight is the number of lines of an entry. A divider needs an empty line before it,
// unless it is the first thing in the column.
func entryHeight(d directory, first bool) int {
	if d.isDivider() && !first {
		return dividerDirHeight
	}
	return 1
}

// columnHeight is the number of lines that the whole column needs
func (s *Model) columnHeight(col int) int {
	total := 0
	for k, i := range s.columnEntries(col) {
		total += entryHeight(s.directories[i], k == 0)
	}
	return total
}

func (s *Model) ListUp() { s.stepInColumn(-1, true) }

func (s *Model) ListDown() { s.stepInColumn(1, true) }

// stepInColumn moves the cursor by delta directories inside its column. With wrap, it continues
// from the other end after the last or the first directory, otherwise it stops there.
func (s *Model) stepInColumn(delta int, wrap bool) {
	items := s.selectable(s.cursorColumn())
	if len(items) == 0 {
		return
	}
	pos := slices.Index(items, s.cursor)
	if pos < 0 {
		pos = 0
	}
	next := pos + delta
	if wrap {
		next = (next%len(items) + len(items)) % len(items)
	} else {
		next = min(max(next, 0), len(items)-1)
	}
	s.cursor = items[next]
}

// Column returns the column that the cursor is in
func (s *Model) Column() int { return s.cursorColumn() }

// SwitchColumn moves the cursor to the other column, to the directory that is the closest to the same row.
// It returns false if the other column has no directories.
func (s *Model) SwitchColumn(col int) bool {
	if s.isCursorInvalid() || s.cursorColumn() == col {
		return false
	}
	targets := s.selectable(col)
	if len(targets) == 0 {
		return false
	}
	row := s.rowOf(s.cursor)
	best, bestDist := targets[0], -1
	for _, i := range targets {
		dist := max(s.rowOf(i)-row, row-s.rowOf(i))
		if bestDist < 0 || dist < bestDist {
			best, bestDist = i, dist
		}
	}
	s.cursor = best
	return true
}

// rowOf is the line where the directory is in its column, when the column is not scrolled
func (s *Model) rowOf(index int) int {
	row := 0
	for k, i := range s.columnEntries(s.directories[index].column()) {
		if i == index {
			return row + entryHeight(s.directories[i], k == 0) - 1
		}
		row += entryHeight(s.directories[i], k == 0)
	}
	return row
}

// JumpUp moves the cursor up by the configured jump size, like in the file panel
func (s *Model) JumpUp() { s.stepInColumn(-jumpSize(), false) }

// JumpDown moves the cursor down by the configured jump size, like in the file panel
func (s *Model) JumpDown() { s.stepInColumn(jumpSize(), false) }

func jumpSize() int {
	if common.Config.JumpScrollSize <= 0 {
		return defaultJumpScrollSize
	}
	return common.Config.JumpScrollSize
}

// sectionStarts returns the indexes of the first directory of every section of the column
func (s *Model) sectionStarts(col int) []int {
	var starts []int
	prevDivider := true
	for _, i := range s.columnEntries(col) {
		if s.directories[i].isDivider() {
			prevDivider = true
			continue
		}
		if prevDivider {
			starts = append(starts, i)
		}
		prevDivider = false
	}
	return starts
}

// SectionUp moves the cursor to the first directory of the previous section
func (s *Model) SectionUp() {
	starts := s.sectionStarts(s.cursorColumn())
	if len(starts) == 0 {
		return
	}
	current := 0
	for i, start := range starts {
		if start > s.cursor {
			break
		}
		current = i
	}
	s.cursor = starts[max(current-1, 0)]
}

// SectionDown moves the cursor to the first directory of the next section
func (s *Model) SectionDown() {
	for _, start := range s.sectionStarts(s.cursorColumn()) {
		if start > s.cursor {
			s.cursor = start
			return
		}
	}
}

// scrollTo keeps the cursor in the rows that are shown of its column
func (s *Model) scrollTo(col int, rows int) int {
	entries := s.columnEntries(col)
	pos := slices.Index(entries, s.cursor)
	start := min(s.scroll[col], max(len(entries)-1, 0))
	if pos >= 0 {
		start = min(start, pos)
		for start < pos {
			total := 0
			for k := start; k <= pos; k++ {
				total += entryHeight(s.directories[entries[k]], k == start)
			}
			if total <= rows {
				break
			}
			start++
		}
	}
	s.scroll[col] = start
	return start
}
