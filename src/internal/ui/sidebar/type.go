package sidebar

import (
	"charm.land/bubbles/v2/textinput"

	"github.com/yorukot/superfile/src/internal/common"
)

type directory struct {
	Location string `json:"location"`
	Name     string `json:"name"`
	Section  string `json:"-"`
	Icon     string `json:"-"`
	// Key that selects the bookmark when the sidebar is focused. Empty if there is none.
	Shortcut string `json:"-"`
}

type Model struct {
	directories []directory
	renderIndex int
	cursor      int
	rename      textinput.Model
	renameSel   common.InputSelection
	searchSel   common.InputSelection
	renaming    bool
	searchBar   textinput.Model
	pinnedMgr   *PinnedManager
	width       int
	height      int
	// maxHeight, when set, lets the sidebar shrink to its content
	maxHeight int
	disabled  bool
	sections  []string
}
