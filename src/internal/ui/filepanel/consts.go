package filepanel

import (
	"time"

	"github.com/yorukot/superfile/src/internal/common"
)

const (
	remoteMinReRenderTime = 500 * time.Millisecond

	contentPadding = 3 // Title + Searchbar + middle border line
	MinHeight      = contentPadding + common.BorderPadding + 1
	MinWidth       = 18 // minimal width for rename input to render

	FileSizeColumnWidth       = 15
	ModifyTimeSizeColumnWidth = 18
	PermissionsColumnWidth    = 12
	PropertyColumnWidth       = 28
	ColumnHeaderHeight        = 1

	// Delimiter between columns in the file panel.
	ColumnDelimiter      = "  "
	ReRenderChunkDivisor = 100
	ReRenderMaxDelay     = 3

	nonFocussedPanelReRenderTime = 3 * time.Second

	emptyCursor = " "
)

const freeSpaceRefreshInterval = 2 * time.Second
