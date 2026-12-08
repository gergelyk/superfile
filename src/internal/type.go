package internal

import (
	"sync"
	"time"

	zoxidelib "github.com/lazysegtree/go-zoxide"

	"github.com/yorukot/superfile/src/internal/ui/helpmenu"
	"github.com/yorukot/superfile/src/internal/ui/spferror"

	"github.com/yorukot/superfile/src/internal/editors"
	"github.com/yorukot/superfile/src/internal/remote"
	"github.com/yorukot/superfile/src/internal/ui/clipboard"
	"github.com/yorukot/superfile/src/internal/ui/editorpicker"
	"github.com/yorukot/superfile/src/internal/ui/sortmodel"

	"github.com/yorukot/superfile/src/internal/ui/filemodel"

	"github.com/yorukot/superfile/src/internal/ui/metadata"
	"github.com/yorukot/superfile/src/internal/ui/notify"
	"github.com/yorukot/superfile/src/internal/ui/processbar"
	"github.com/yorukot/superfile/src/internal/ui/sidebar"

	"charm.land/bubbles/v2/textinput"

	"github.com/yorukot/superfile/src/internal/ui/prompt"
	"github.com/yorukot/superfile/src/internal/ui/remotemodal"
	zoxideui "github.com/yorukot/superfile/src/internal/ui/zoxide"
)

// Type representing the type of focused panel
type focusPanelType int

type modelQuitStateType int

// Constants for panel with no focus
const (
	nonePanelFocus focusPanelType = iota
	processBarFocus
	sidebarFocus
	metadataFocus
	clipboardFocus
)

const (
	notQuitting modelQuitStateType = iota
	quitInitiated
	quitConfirmationInitiated
	quitConfirmationReceived
	quitDone
)

// Main model
// TODO : We could consider using *model as tea.Model, instead of model.
// for reducing re-allocations. The struct is 20K bytes. But this could lead to
// issues like race conditions and whatnot, which are hidden since we are creating
// new model in each tea update.
type model struct {
	// exifGPS is the location of the image shown in the EXIF dialog
	exifGPS        exifGPS
	spinnerTicking bool
	// startDir is the working directory the app was started in
	startDir string
	// dirSizeVersion is the last version of the counted directory sizes that the panels were updated for
	dirSizeVersion uint64
	// thumbsBusy counts the running thumbnail generations by directory
	thumbsBusy map[string]int

	// Main Panels
	fileModel       filemodel.Model
	sidebarModel    sidebar.Model
	processBarModel processbar.Model
	clipboard       clipboard.Model
	clipboardWriter func(string) error
	focusPanel      focusPanelType
	sidebarShown    bool // sidebar visibility used for the current layout

	// Modals
	notifyModel     notify.Model
	bulkRename      *bulkRenameState
	regexRename     *regexRenameState
	compress        *compressDialog
	passwordPrompt  *passwordPrompt
	pendingTransfer *pendingTransfer
	pendingPaste    *pendingPaste
	pendingUnpin    string
	// pendingUnpinName is the name of the bookmark to unpin, as the same location can be bookmarked twice
	pendingUnpinName string
	pendingSymlinks  []string
	typingModal      typingModal
	helpMenu         helpmenu.Model
	promptModal      prompt.Model
	zoxideModal      zoxideui.Model
	remoteModal      remotemodal.Model
	sortModal        sortmodel.Model
	editorPicker     editorpicker.Model
	// gitInfos caches the branch and status shown in the file panels, by directory
	gitInfos map[string]gitInfoEntry
	// thumbInfos caches the state of the thumbnails shown in the file panels, by directory
	thumbInfos map[string]thumbInfoEntry
	// gitDir, gitBranches and gitStaging hold the state of the git dialogs
	gitDir      string
	gitBranches []gitBranch
	// gitBranchFilter is the text typed in the branch picker to search
	gitBranchFilter string
	// gitBranchSearching is true while typing goes to the filter, it starts with /
	gitBranchSearching bool
	gitLog             []gitLogItem
	pendingGit         *gitPending
	gitStaging         *gitStaging
	// pickerPurpose tells what editorPicker lists, as it is also used for other choices than editors
	pickerPurpose pickerPurpose
	// pendingContainers are the names of the containers listed in the picker
	pendingContainers []string
	// pendingTrash are the trash:/// URIs listed in the picker
	pendingTrash []string
	// pendingUnmount is the mount point that the user is asked to confirm to unmount
	pendingUnmount string
	// pendingRestoreItem is the restore of a backup that waits for confirmation
	pendingRestoreItem *pendingRestore
	// pendingBookmark is the bookmark that the connection dialog is opened from
	pendingBookmark string
	// pendingBookmarkHost is the server of that bookmark
	pendingBookmarkHost remote.Host
	// pendingBookmarkLoc is the location of that bookmark
	pendingBookmarkLoc string
	pendingEditors     []editors.Editor
	pendingEditPath    string
	spfError           spferror.Model
	mutexErrorModal    sync.Mutex

	// Zoxide client for directory tracking
	zClient *zoxidelib.Client

	fileMetaData metadata.Model

	// no use directly for increment, use nextIoReqCnt
	ioReqCnt int32

	modelQuitState       modelQuitStateType
	firstTextInput       bool
	toggleFooter         bool
	footerPeek           bool // footer is shown only until the focus leaves it
	terminalPolling      bool // the periodic check of the directory of the shell is scheduled
	terminalLarge        bool // the terminal covers the whole window, not only the footer
	terminalOpen         bool // the terminal covers the footer
	terminalClosedAt     time.Time
	terminalClosedLarge  bool
	terminalBlurAt       time.Time
	terminalBlurLarge    bool
	terminalBlur         bool // the terminal stays visible, but the file panel gets the keys
	firstLoadingComplete bool
	firstUse             bool

	// This entirely disables metadata fetching. Used in test model
	disableMetadata bool

	// Height in number of lines of actual viewport of
	// main panel and sidebar excluding border
	mainPanelHeight int

	// Height in number of lines of actual viewport of
	// footer panels - process/metadata/clipboard - excluding border
	footerHeight int
	fullWidth    int
	fullHeight   int

	// whether usable trash directory exists or not
	hasTrash bool
}

type typingModal struct {
	location  string
	open      bool
	textInput textinput.Model
	// md5Sources is set when the modal asks for the name of the checksum file for these files
	md5Sources []string
	// pinLocation is set when the modal asks for the name of a bookmark for that location
	pinLocation string
	// git is set when the modal asks for a git branch name or commit message
	git *gitOp
	// filter is set when the modal asks for the filter of the focused panel
	filter bool
	// The name up to nameSelectEnd (runes) is selected, typing replaces it
	nameSelected  bool
	nameSelectEnd int
	// err is shown under the input, and the modal stays open
	err string
}

type editorFinishedMsg struct{ err error }
