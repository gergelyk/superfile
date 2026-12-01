package internal

import (
	"github.com/yorukot/superfile/src/internal/common"
)

// ================ String method for easy logging =====================

func (f focusPanelType) String() string {
	switch f {
	case nonePanelFocus:
		return "nonePanelFocus"
	case processBarFocus:
		return "processBarFocus"
	case sidebarFocus:
		return "sidebarFocus"
	case metadataFocus:
		return "metadataFocus"
	case clipboardFocus:
		return "clipboardFocus"
	default:
		return common.InvalidTypeString
	}
}
