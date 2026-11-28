package sidebar

import (
	"log/slog"

	"github.com/yorukot/superfile/src/internal/common"
)

func (s *Model) ListUp() {
	slog.Debug("controlListUp called", "cursor", s.cursor,
		"renderIndex", s.renderIndex, "directory count", len(s.directories))
	if s.NoActualDir() {
		return
	}
	if s.cursor > 0 {
		// Not at the top, can safely decrease
		s.cursor--
	} else {
		// We are at the top. Move to the bottom
		s.cursor = len(s.directories) - 1
	}
	// We should update even if cursor is at divider for now
	// Otherwise dividers are sometimes skipped in render in case of
	// large pinned directories
	s.updateRenderIndex()
	if s.directories[s.cursor].isDivider() {
		// cause another listUp trigger to move up.
		s.ListUp()
	}
}

func (s *Model) ListDown() {
	slog.Debug("controlListDown called", "cursor", s.cursor,
		"renderIndex", s.renderIndex, "directory count", len(s.directories))
	if s.NoActualDir() {
		return
	}
	if s.cursor < len(s.directories)-1 {
		// Not at the bottom, can safely increase
		s.cursor++
	} else {
		// We are at the bottom. Move to the top
		s.cursor = 0
	}

	// We should update even if cursor is at divider for now
	// Otherwise dividers are sometimes skipped in render in case of
	// large pinned directories
	s.updateRenderIndex()

	// Move below special divider directories
	if s.directories[s.cursor].isDivider() {
		// cause another listDown trigger to move down.
		s.ListDown()
	}
}

// Return till what indexes we will render, if we start from startIndex
// if returned value is `startIndex - 1`, that means nothing can be rendered
// This could be made constant time by keeping Indexes ot special directories saved,
// but that too much.
func (s *Model) lastRenderedIndex(startIndex int) int {
	mainPanelHeight := s.height - common.BorderPadding
	curHeight := sideBarInitialHeight
	endIndex := startIndex - 1
	for i := startIndex; i < len(s.directories); i++ {
		curHeight += s.directories[i].requiredHeight()
		if curHeight > mainPanelHeight {
			break
		}
		endIndex = i
	}
	return endIndex
}

// Return what will be the startIndex, if we end at endIndex
// if returned value is `endIndex + 1`, that means nothing can be rendered
func (s *Model) firstRenderedIndex(endIndex int) int {
	mainPanelHeight := s.height - common.BorderPadding

	// This should ideally never happen. Maybe we should panic ?
	if endIndex >= len(s.directories) {
		return endIndex + 1
	}

	curHeight := sideBarInitialHeight
	startIndex := endIndex + 1
	for i := endIndex; i >= 0; i-- {
		curHeight += s.directories[i].requiredHeight()
		if curHeight > mainPanelHeight {
			break
		}
		startIndex = i
	}
	return startIndex
}

func (s *Model) updateRenderIndex() {
	if len(s.directories) == 0 {
		s.renderIndex = 0
		return
	}
	// Case I : New cursor moved above current renderable range
	if s.cursor < s.renderIndex {
		// We will start rendering from there
		s.renderIndex = s.cursor
		return
	}

	curEndIndex := s.lastRenderedIndex(s.renderIndex)

	// Case II : new cursor also comes in range of rendered directories
	// Taking this case later avoid extra lastRenderedIndex() call
	if s.renderIndex <= s.cursor && s.cursor <= curEndIndex {
		// no need to update s.renderIndex
		return
	}

	// Case III : New cursor is too below
	if curEndIndex < s.cursor {
		s.renderIndex = s.firstRenderedIndex(s.cursor)
		return
	}

	// Code should never reach here
	slog.Error("Unexpected situation in updateRenderIndex", "cursor", s.cursor,
		"renderIndex", s.renderIndex, "directory count", len(s.directories))
}

// moveBy moves the cursor by n directories (skipping dividers), stopping at the first or last one
func (s *Model) moveBy(n int) {
	if s.NoActualDir() {
		return
	}
	step := 1
	if n < 0 {
		step = -1
		n = -n
	}
	for ; n > 0; n-- {
		next := s.cursor + step
		for next >= 0 && next < len(s.directories) && s.directories[next].isDivider() {
			next += step
		}
		if next < 0 || next >= len(s.directories) {
			break
		}
		s.cursor = next
	}
	s.updateRenderIndex()
}

// JumpUp moves the cursor up by the configured jump size, like in the file panel
func (s *Model) JumpUp() { s.moveBy(-jumpSize()) }

// JumpDown moves the cursor down by the configured jump size, like in the file panel
func (s *Model) JumpDown() { s.moveBy(jumpSize()) }

func jumpSize() int {
	if common.Config.JumpScrollSize <= 0 {
		return defaultJumpScrollSize
	}
	return common.Config.JumpScrollSize
}

// sectionStarts returns the indexes of the first directory of every section
func (s *Model) sectionStarts() []int {
	var starts []int
	for i := range s.directories {
		// The first section has no divider
		if s.directories[i].isDivider() {
			continue
		}
		if i == 0 || s.directories[i-1].isDivider() {
			starts = append(starts, i)
		}
	}
	return starts
}

// SectionUp moves the cursor to the first directory of the previous section
func (s *Model) SectionUp() {
	starts := s.sectionStarts()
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
	s.updateRenderIndex()
}

// SectionDown moves the cursor to the first directory of the next section
func (s *Model) SectionDown() {
	for _, start := range s.sectionStarts() {
		if start > s.cursor {
			s.cursor = start
			s.updateRenderIndex()
			return
		}
	}
}
