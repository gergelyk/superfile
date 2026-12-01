package sidebar

import (
	"github.com/yorukot/superfile/src/pkg/utils"
)

// These are effectively consts
// Had to use `var` as go doesn't allows const structs
var homeDividerDir = directory{ //nolint: gochecknoglobals // This is more like a const.
	Name:     "",
	Location: "Home+-*/=?",
}

var pinnedDividerDir = directory{ //nolint: gochecknoglobals // This is more like a const.
	Name:     "",
	Location: "Pinned+-*/=?",
}

var remoteDividerDir = directory{ //nolint: gochecknoglobals // This is more like a const.
	Name:     "",
	Location: "Remote+-*/=?",
}

var dockerDividerDir = directory{ //nolint: gochecknoglobals // This is more like a const.
	Name:     "",
	Location: "Docker+-*/=?",
}

var diskDividerDir = directory{ //nolint: gochecknoglobals // This is more like a const.
	Name:     "",
	Location: "Disks+-*/=?",
}

var defaultSectionSlice = []string{ //nolint: gochecknoglobals // This is more like a const.
	utils.SidebarSectionHome, utils.SidebarSectionPinned, utils.SidebarSectionDisks,
}

// UI dimension constants for sidebar
const (
	defaultJumpScrollSize = 5

	// dividerDirHeight is the number of lines of a divider: an empty line and the title
	dividerDirHeight = 2

	minHeight = 5
	minWidth  = 7

	// columnGap is the width of the separator between the columns
	columnGap = 3
)

const (
	sidebarTitle       = "Bookmarks"
	sidebarReturnHint  = "Esc -> close"
	sidebarUnmountHint = "ctrl+d -> unmount"
	sidebarRenameHint  = "ctrl+e -> rename"

	// Total widths needed to show the title and the hint in the border without truncating them
	minTitleSidebarWidth       = 16
	minReturnHintSidebarWidth  = 18
	minUnmountHintSidebarWidth = 44
)
