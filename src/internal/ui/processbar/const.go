package processbar

const (
	// Min width and height for borders
	minHeight = 2
	minWidth  = 2

	// This should allow smooth tracking of 5-10 active processes
	// In case we have issues in future, we could attempt to change this
	msgChannelSize = 50

	// UI dimension constants for process bar rendering
	// borderSize is the border width for the process bar panel
	borderSize = 2

	// processNameTruncatePadding is the space reserved for ellipsis, icon and percentage in process name
	processNameTruncatePadding = 12

	// linesPerProcess is the number of lines needed to render one process
	linesPerProcess = 1

	// maxDetailSources is the number of source paths listed in the details
	maxDetailSources = 15

	// rowPrefixWidth is the cursor and "HH:MM:SS "
	rowPrefixWidth = 2 + 9
)
