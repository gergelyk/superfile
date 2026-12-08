package filepanel

import (
	"os"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	"charm.land/lipgloss/v2"

	"github.com/yorukot/superfile/src/internal/common"
	"github.com/yorukot/superfile/src/internal/ui/sortmodel"
	"github.com/yorukot/superfile/src/internal/ui/terminal"
)

// Make sure to use New() to ensure that maps are initialized
// zero value `Model{}`, or direct initialization should be avoided
// or used very carefully if needed
type Model struct {

	// Note: We have tried to minimize direct access to cursor,
	// and read it via GetCursor() at most places, to make it easier
	// to find and harder to cause bugs of invalid value getting set to cursor
	cursor      int
	renderIndex int
	IsFocused   bool
	// Terminal is the shell of the panel, nil until it is first opened
	Terminal *terminal.Session
	// GitInfo is the branch and status of the repository of the directory, shown in the bottom left corner
	GitInfo string
	// GitMarks are the git status marks of the items by name, nil outside of a repository
	GitMarks map[string]GitMark
	// GitMarkSpace reserves the room of the marks and of the status row inside a repository, also while
	// the git status is being read, so that the list does not change when the status arrives
	GitMarkSpace bool
	// SpecialDirs tells by name which subdirectories contain .git
	SpecialDirs map[string]common.DirKind
	// Filter is a list of glob patterns separated by |, only files matching one of them are shown
	Filter string
	// IgnoredMode tells how the items that git ignores (.gitignore) are shown
	IgnoredMode IgnoredMode
	// DotFilesHidden tells whether the last update left out the items that start with a dot
	DotFilesHidden bool
	// Thumbnails tells the state of the .thumbs directory, shown in the bottom right corner
	Thumbnails ThumbnailState
	Location   string

	// BookmarkName is the name of the bookmark the panel was opened from, while the panel stays inside
	// BookmarkLocation
	BookmarkName     string
	BookmarkLocation string

	// Free space of the filesystem of Location, refreshed periodically while rendering
	freeSpaceText     string
	freeSpaceLocation string
	freeSpaceUpdated  time.Time
	// Dimension fields
	width  int // Total width including borders
	height int // Total height including borders

	SortKind     sortmodel.SortKind
	SortReversed bool

	PanelMode PanelMode
	// key is file location, value order of selection
	selected           map[string]int
	selectOrderCounter int
	element            []Element
	layout             nameLayout
	DirectoryRecords   map[string]directoryRecord
	Rename             textinput.Model
	Renaming           bool
	RenameSelected     bool // name up to RenameSelectEnd is selected; typing replaces it
	RenameSelectEnd    int  // selection end in runes. The file extension is not selected
	SearchBar          textinput.Model
	SearchSel          common.InputSelection
	LastTimeGetElement time.Time
	TargetFile         string             // filename to position cursor on after load
	columns            []columnDefinition // columns for rendering
	// Property is shown in an additional column on the right. Empty means none.
	Property string
	// refreshing is set while a remote directory is reloaded after a change, refreshUntil is a safety limit
	refreshing   bool
	refreshUntil time.Time
}

// Record for directory navigation
type directoryRecord struct {
	directoryCursor int
	directoryRender int
}

// Element within a file panel
// IgnoredMode is how the items ignored by git are shown
type IgnoredMode int

const (
	IgnoredVisible IgnoredMode = iota
	IgnoredDimmed
	IgnoredHidden
)

// ThumbnailState is the state of the thumbnails of the directory
type ThumbnailState int

const (
	ThumbnailsNone ThumbnailState = iota
	ThumbnailsUpToDate
	ThumbnailsOutdated
	ThumbnailsGenerating
)

// GitMark is the status character of an item and its color
type GitMark struct {
	Char  string
	Color string
}

type Element struct {
	Name      string
	Location  string
	Directory bool
	Info      os.FileInfo
	// Ignored is set for the items that git ignores, when the panel shows them dimmed
	Ignored bool
}

// parentElementName is the name of the optional first item that leads to the parent directory
const parentElementName = ".."

// IsParentLocation reports whether the location is the parent directory item (dir/..)
func IsParentLocation(location string) bool {
	return strings.HasSuffix(location, "/"+parentElementName)
}

// Type representing the mode of the panel
type PanelMode uint

// Constants for select mode or browser mode
const (
	SelectMode PanelMode = iota
	BrowserMode
)

type sliceOrderFunc func(i, j int) bool

type columnRenderer func(indexElement int, columnWidth int) string

type columnDefinition struct {
	Name         string
	Size         int
	HeaderAlign  lipgloss.Position
	columnRender columnRenderer
	isProperty   bool
}
