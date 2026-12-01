package internal

import (
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/yorukot/superfile/src/config/icon"
	"github.com/yorukot/superfile/src/internal/archive"
	"github.com/yorukot/superfile/src/internal/common"
	"github.com/yorukot/superfile/src/internal/remote"
	"github.com/yorukot/superfile/src/pkg/utils"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/barasher/go-exiftool"

	"github.com/yorukot/superfile/src/internal/ui/filemodel"
	"github.com/yorukot/superfile/src/internal/ui/filepanel"
	"github.com/yorukot/superfile/src/internal/ui/metadata"
	"github.com/yorukot/superfile/src/internal/ui/notify"
	"github.com/yorukot/superfile/src/internal/ui/preview"

	variable "github.com/yorukot/superfile/src/config"
	"github.com/yorukot/superfile/src/internal/ui/remotemodal"
	zoxideui "github.com/yorukot/superfile/src/internal/ui/zoxide"
	stringfunction "github.com/yorukot/superfile/src/pkg/string_function"
)

// These represent model's state information, its not a global preperty
var (
	LastTimeCursorMove = [2]int{int(time.Now().UnixMicro()), 0} //nolint: gochecknoglobals // TODO: Move to model struct
	et                 *exiftool.Exiftool                       //nolint: gochecknoglobals // TODO: Move to model struct
)

// Initialize and return model with default configs
// It returns only tea.Model because when it used in main, the return value
// is passed to tea.NewProgram() which accepts tea.Model
// Either way type 'model' is not exported, so there is not way main package can
// be aware of it, and use it directly
func InitialModel(firstPanelPaths []string, focusedPanel int, previewOpen *bool, firstUseCheck bool) tea.Model {
	toggleDotFile, toggleFooter, zClient := initialConfig(firstPanelPaths)
	m := defaultModelConfig(toggleDotFile, toggleFooter, firstUseCheck, firstPanelPaths, zClient)
	m.fileModel.FocusPanel(focusedPanel)
	if previewOpen != nil {
		m.fileModel.FilePreview.SetOpen(*previewOpen)
	}
	return m
}

// Init function to be called by Bubble tea framework, sets windows title,
// cursos blinking and starts message streamming channel
// Note : What init should do, for example read file panel data, read sidebar directories, and
// disk, is being done in at the creation of model of object. Right now creation of model object
// and its initialization isn't well separated.
func (m *model) Init() tea.Cmd {
	return tea.Batch(
		textinput.Blink, // Assuming textinput.Blink is a valid command
		processCmdToTeaCmd(m.processBarModel.GetListenCmd()),
	)
}

// Update function for bubble tea to provide internal communication to the
// application
func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	slog.Debug("model.Update() called", "msgType", reflect.TypeOf(msg))

	var sidebarCmd, inputCmd, updateCmd, panelCmd,
		metadataCmd, filePreviewCmd, helpMenuCmd, resizeCmd tea.Cmd

	// These are above the key message handing to prevent issues with firstKeyInput
	// if someone presses `/` to focus to searchBar, searchBar will otherwise
	// get `/` input too.
	sidebarCmd = m.sidebarModel.UpdateState(msg)
	// Necessary for blinking. Can't do this in HandleKey, as we only pass KeyMsg there
	helpMenuCmd = m.helpMenu.HandleTeaMsg(msg)

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		resizeCmd = m.handleWindowResize(msg)
	case tea.MouseMsg:
		m.handleMouseMsg(msg)
	case tea.KeyPressMsg:
		inputCmd = m.handleKeyInput(msg)

	// Has to handle zoxide messages separately as they could be generated via
	// zoxide update commands, or batched commands from textinput
	// Cannot do it like processbar messages
	case spinnerTickMsg:
		m.spinnerTicking = false
		if v := filepanel.DirSizeVersion(); v != m.dirSizeVersion {
			m.dirSizeVersion = v
			m.fileModel.UpdateFilePanelsIfNeeded(true)
		}
	case PropertiesReadyMsg:
		// A column property is ready. The view is rendered again after every update.
	case remote.UpdatedMsg:
		m.fileModel.UpdateFilePanelsIfNeeded(true)
		m.fileMetaData.SetBlank()
	case remotemodal.ResultMsg:
		updateCmd = m.handleRemoteResult(msg)
	case zoxideui.UpdateMsg:
		slog.Debug("Got ModelUpdate message", "id", msg.GetReqID())
		updateCmd = msg.Apply(&m.zoxideModal)

	// Its a pain to interconvert commands like processBar
	case preview.UpdateMsg:
		slog.Debug("Got ModelUpdate message", "id", msg.GetReqID())
		updateCmd = m.fileModel.UpdatePreviewPanel(msg)
	case ModelUpdateMessage:
		slog.Debug("Got ModelUpdate message", "id", msg.GetReqID())
		updateCmd = msg.ApplyToModel(m)

	default:
		slog.Debug("Message of type that is not explicitly handled")
	}

	resizeCmd = tea.Batch(resizeCmd, m.endFooterPeek())

	// This is needed for blink, etc to work
	panelCmd = m.updateComponentState(msg)

	m.updateModelStateAfterMsg()
	gitCmd := tea.Batch(m.refreshGitInfo(), m.refreshThumbInfo())
	if m.sidebarShown != m.sidebarVisible() {
		resizeCmd = tea.Batch(resizeCmd, m.setMainModelDimensions())
	}
	filePreviewCmd = m.fileModel.GetFilePreviewCmd(false)

	metadataCmd = tea.Batch(m.getMetadataCmd(), m.getSelectionUsageCmd())

	return m, tea.Batch(sidebarCmd, helpMenuCmd, inputCmd, updateCmd,
		panelCmd, metadataCmd, filePreviewCmd, resizeCmd, m.spinnerCmd(), gitCmd)
}

func (m *model) handleMouseMsg(msg tea.MouseMsg) {
	if click, ok := msg.(tea.MouseClickMsg); ok && click.Button == tea.MouseLeft {
		m.focusRegionAt(click.X, click.Y)
		return
	}
	msgStr := msg.String()
	if msgStr == "wheelup" || msgStr == "wheeldown" {
		wheelMainAction(msgStr, m)
	} else {
		slog.Debug("Mouse event of type that is not handled", "msg", msgStr)
	}
}

func (m *model) updateModelStateAfterMsg() {
	m.sidebarModel.UpdateDirectories()
	m.fileModel.UpdateFilePanelsIfNeeded(false)
	// TODO: Move to utility
	if m.focusPanel != metadataFocus {
		m.fileMetaData.ResetRender()
	}
	// TODO: Entirely remove the need of this variable, and handle first loading via Init()
	// Init() should return a basic model object with all IO waiting via a tea.Cmd
	if !m.firstLoadingComplete {
		m.firstLoadingComplete = true
	}
}

// Note : Maybe we should not trigger metadata fetch for updates
// that dont change the currently selected file panel element
// TODO : At least dont trigger metadata fetch when user is scrolling
// through the metadata panel
func (m *model) getMetadataCmd() tea.Cmd {
	if m.disableMetadata {
		return nil
	}
	if m.getFocusedFilePanel().EmptyOrInvalid() {
		m.fileMetaData.SetBlank()
		return nil
	}
	selectedItem := m.getFocusedFilePanel().GetFocusedItem()
	metadataFocused := m.focusPanel == metadataFocus
	// Note : This will cause metadata not being refreshed there is any file update events.
	// We can have a cache with TTL or watch filesystem changes to fix this
	if selectedItem.Location == m.fileMetaData.GetMetadataLocation() &&
		metadataFocused == m.fileMetaData.GetMetadataExpectedFocused() {
		return nil
	}

	if metadataFocused {
		m.fileMetaData.DropMetadataIfInCache(selectedItem.Location)
	}

	if m.fileMetaData.UpdateMetadataIfExistsInCache(selectedItem.Location, metadataFocused) {
		return nil
	}

	m.fileMetaData.SetMetadataLocationAndFocused(selectedItem.Location, metadataFocused)

	if m.fileMetaData.IsBlank() {
		m.fileMetaData.SetInfoMsg(icon.InOperation + icon.Space + "Loading metadata...")
	}

	reqCnt := m.nextIoReqCnt()
	// If there are too many metadata fetches, we need to have a cache with path as a key
	// and timeout based eviction
	slog.Debug("Submitting metadata fetch request", "id", reqCnt, "path", selectedItem.Location)
	return func() tea.Msg {
		return NewMetadataMsg(
			metadata.GetMetadata(selectedItem.Location, metadataFocused, et), metadataFocused, reqCnt)
	}
}

// getSelectionUsageCmd computes the cumulative size of the items selected in the focused file panel
// whenever the selection changes.
func (m *model) getSelectionUsageCmd() tea.Cmd {
	if m.disableMetadata {
		return nil
	}
	paths := m.getFocusedFilePanel().GetSelectedLocations()
	slices.Sort(paths)
	key := strings.Join(paths, "\x00")
	if key == m.fileMetaData.GetSelectionKey() {
		return nil
	}
	m.fileMetaData.ExpectSelection(key)
	if len(paths) == 0 {
		return nil
	}
	reqCnt := m.nextIoReqCnt()
	slog.Debug("Submitting selection size request", "id", reqCnt, "count", len(paths))
	return func() tea.Msg {
		return NewSelectionUsageMsg(key, metadata.DiskUsage(paths), reqCnt)
	}
}

// Adjust window size based on msg information
// PropertiesReadyMsg is sent when a property shown in a file panel column was computed
type PropertiesReadyMsg struct{}

func (m *model) handleWindowResize(msg tea.WindowSizeMsg) tea.Cmd {
	m.fullHeight = msg.Height
	m.fullWidth = msg.Width
	m.setHeightValues()
	return m.updateComponentDimensions()
}

func (m *model) setHeightValues() {
	//nolint: gocritic // This is to be separated out to a function, and made better later. No need to refactor here
	if !m.toggleFooter {
		m.footerHeight = 0
	} else if m.fullHeight < common.HeightBreakA {
		m.footerHeight = 8
	} else if m.fullHeight < common.HeightBreakB {
		m.footerHeight = 9
	} else if m.fullHeight < common.HeightBreakC {
		m.footerHeight = 10
	} else if m.fullHeight < common.HeightBreakD {
		m.footerHeight = 11
	} else {
		m.footerHeight = 12
	}
	// TODO : Make it grow even more for bigger screen sizes.
	// TODO : Calculate the value , instead of manually hard coding it.

	// Main panel height = Total terminal height- 2(file panel border) - footer height
	m.mainPanelHeight = m.fullHeight - common.BorderPadding - utils.FullFooterHeight(m.footerHeight, m.toggleFooter) -
		utils.PathBarHeight
}

func (m *model) updateComponentDimensions() tea.Cmd {
	m.setHelpMenuSize()
	m.setPromptModelSize()
	m.setZoxideModelSize()
	m.setFooterComponentSize()

	// File preview panel requires explicit height update, unlike sidebar/file panels
	// which receive height as render parameters and update automatically on each frame
	// Force re-render of preview content with new dimensions
	return m.setMainModelDimensions()
}

// sidebarVisible reports whether the sidebar takes space in the layout.
// Bookmarks are shown in a dialog on top of the panels, so they never do.
func (m *model) sidebarVisible() bool {
	return false
}

// bookmarksDialogSize returns the total size of the bookmarks dialog
func (m *model) bookmarksDialogSize() (int, int) {
	const maxHeight = 28
	return min(common.BookmarksDialogWidth, m.fullWidth), min(maxHeight, max(m.fullHeight-common.BorderPadding, 0))
}

func (m *model) sidebarTotalWidth() int {
	if !m.sidebarVisible() {
		return 0
	}
	return common.Config.SidebarWidth + common.BorderPadding
}

func (m *model) setMainModelDimensions() tea.Cmd {
	fileModelWidth := m.fullWidth
	m.sidebarShown = m.sidebarVisible()
	m.fileModel.SidebarTotalWidth = m.sidebarTotalWidth()
	fileModelWidth -= m.fileModel.SidebarTotalWidth
	width, height := m.bookmarksDialogSize()
	m.sidebarModel.SetWidth(width)
	m.sidebarModel.SetMaxHeight(height)
	return m.fileModel.SetDimensions(fileModelWidth, m.mainPanelHeight+common.BorderPadding)
}

// Set help menu size
func (m *model) setHelpMenuSize() {
	height := m.fullHeight - common.BorderPadding
	width := m.fullWidth - common.BorderPadding
	if m.fullHeight > common.HeightBreakB {
		height = 30
	}
	if m.fullWidth > common.ResponsiveWidthThreshold {
		width = 90
	}
	m.helpMenu.SetDimensions(width, height)
}

func (m *model) setPromptModelSize() {
	// Scale prompt model's maxHeight - 33% of total height
	m.promptModal.SetMaxHeight(m.fullHeight / 3) //nolint:mnd // modal uses third height for layout

	// Scale prompt model's maxHeight - 50% of total height
	m.promptModal.SetWidth(m.fullWidth / 2) //nolint:mnd // modal uses half width for layout
}

func (m *model) setZoxideModelSize() {
	// Scale zoxide model's maxHeight - 50% of total height to accommodate scroll indicators
	m.zoxideModal.SetMaxHeight(m.fullHeight / 2) //nolint:mnd // modal uses half height for layout

	// Scale zoxide model's width - 50% of total width
	m.zoxideModal.SetWidth(m.fullWidth / 2) //nolint:mnd // modal uses half width for layout
}

func (m *model) setFooterComponentSize() {
	var width, clipBoardwidth, height int
	height = m.footerHeight + common.BorderPadding
	width = m.fullWidth / utils.CntFooterPanels
	clipBoardwidth = width + m.fullWidth%utils.CntFooterPanels
	m.fileMetaData.SetDimensions(width, height)
	m.processBarModel.SetDimensions(width, height)
	m.clipboard.SetDimensions(clipBoardwidth, height)
}

// Identify the current state of the application m and properly handle the
// msg keybind pressed
func (m *model) handleKeyInput(msg tea.KeyPressMsg) tea.Cmd { //nolint:funlen // dispatcher
	slog.Debug("model.handleKeyInput", "msg", msg, "typestr", msg.String(),
		"code", msg.Code, "text", msg.Text, "mod", msg.Mod)
	slog.Debug("model.handleKeyInput. model info. ",
		"fileModel.FocusedPanelIndex", m.fileModel.FocusedPanelIndex,
		"filePanel.isFocused", m.getFocusedFilePanel().IsFocused,
		"filePanel.panelMode", m.getFocusedFilePanel().PanelMode,
		"typingModal.open", m.typingModal.open,
		"notifyModel.open", m.notifyModel.IsOpen(),
		"promptModal.open", m.promptModal.IsOpen(),
		"fileModel.renaming", m.fileModel.Renaming,
		"searchBar.focused", m.getFocusedFilePanel().SearchBar.Focused(),
		"helpMenu.open", m.helpMenu.IsOpen(),
		"firstTextInput", m.firstTextInput,
		"focusPanel", m.focusPanel,
	)
	if m.firstUse {
		m.firstUse = false
		return nil
	}
	// Two quick Esc presses arrive as one "alt+esc" event, which skips the
	// terminal's escape timeout. Treat it as a plain Esc.
	if msg.Code == tea.KeyEsc && msg.Mod == tea.ModAlt {
		msg = tea.KeyPressMsg{Code: tea.KeyEsc}
	}
	var cmd tea.Cmd
	cdOnQuit := common.Config.CdOnQuit
	switch {
	case m.spfError.IsOpen():
		cmd = m.spfErrorModelOpenKey(msg.String())
	case m.remoteModal.IsOpen():
		cmd = m.remoteModal.HandleKey(msg)
	case m.typingModal.open:
		cmd = m.typingModalOpenKey(msg.String())
	case m.promptModal.IsOpen():
		// Ignore keypress. It will be handled in Update call via
		// updateFilePanelState
		// TODO: Convert that to async via tea.Cmd
	case m.zoxideModal.IsOpen():
		// Ignore keypress. It will be handled in Update call via
		// updateFilePanelState

	// Handles all warn models except the warn model for confirming to quit
	case m.notifyModel.IsOpen():
		cmd = m.notifyModelOpenKey(msg.String())

	case m.regexRename != nil:
		cmd = m.regexRenameKey(msg.String())

	case m.compress != nil:
		cmd = m.compressKey(msg.String())

	case m.passwordPrompt != nil:
		cmd = m.passwordPromptKey(msg.String())

	// If renaming a object
	case m.fileModel.Renaming:
		cmd = m.renamingKey(msg.String())
	case m.sidebarModel.IsRenaming():
		m.sidebarRenamingKey(msg.String())
	// If search bar is open
	case m.getFocusedFilePanel().SearchBar.Focused():
		m.focusOnSearchbarKey(msg.String())
	// If sort options menu is open
	case m.sortModal.IsOpen():
		m.sortOptionsKey(msg.String())
	case m.editorPicker.IsOpen():
		cmd = m.editorPickerKey(msg.String())
	// If help menu is open
	case m.helpMenu.IsOpen():
		m.helpMenu.HandleKey(msg.String())

	// Only navigation, the bookmark shortcuts and tab work in the focused sidebar
	case m.focusPanel == sidebarFocus:
		cmd = m.sidebarKey(msg.String())

	// Esc deselects all items instead of quitting, when no modal is open
	case msg.String() == "esc": //nolint:goconst // key name literal
		m.getFocusedFilePanel().ResetSelected()

	case slices.Contains(common.Hotkeys.Quit, msg.String()):
		m.modelQuitState = quitInitiated

	case slices.Contains(common.Hotkeys.CdQuit, msg.String()):
		m.modelQuitState = quitInitiated
		cdOnQuit = true

	default:
		// Handles general kinds of inputs in the regular state of the application
		cmd = m.mainKey(msg.String())
	}

	// If quiting input pressed, check if has any running process and displays a
	// warn. Otherwise just quits application
	if m.modelQuitState == quitInitiated {
		if m.processBarModel.HasRunningProcesses() {
			// Dont quit now, get a confirmation first.
			m.modelQuitState = quitConfirmationInitiated
			m.warnModalForQuit()
			return cmd
		}
		m.modelQuitState = quitConfirmationReceived
	}
	if m.modelQuitState == quitConfirmationReceived {
		m.quitSuperfile(cdOnQuit)
		return tea.Quit
	}
	return cmd
}

// Update the file panel state. Change name of renamed files, filter out files
// in search, update typingb bar, etc
func (m *model) updateComponentState(msg tea.Msg) tea.Cmd {
	focusPanel := m.getFocusedFilePanel()
	var cmd tea.Cmd
	var action common.ModelAction
	switch {
	case m.firstTextInput:
		m.firstTextInput = false
	case m.fileModel.Renaming:
		if !m.handleRenameSelection(focusPanel, msg) {
			focusPanel.Rename, cmd = common.UpdateTextInput(focusPanel.Rename, msg)
		}
	case focusPanel.SearchBar.Focused():
		if !focusPanel.SearchSel.HandleKey(&focusPanel.SearchBar, msg) {
			focusPanel.SearchBar, cmd = common.UpdateTextInput(focusPanel.SearchBar, msg)
		}
	case m.regexRename != nil:
		if in := m.regexRename.focused(); in != nil {
			if !m.regexRename.sel.HandleKey(in, msg) {
				*in, cmd = common.UpdateTextInput(*in, msg)
			}
			m.regexRename.update()
		}
	case m.compress != nil || m.passwordPrompt != nil:
		cmd = m.updateArchiveDialogInput(msg)
	case m.typingModal.open:
		oldValue := m.typingModal.textInput.Value()
		if !handleNameSelection(&m.typingModal.textInput, &m.typingModal.nameSelected,
			m.typingModal.nameSelectEnd, msg) {
			m.typingModal.textInput, cmd = common.UpdateTextInput(m.typingModal.textInput, msg)
		}
		if m.typingModal.textInput.Value() != oldValue {
			m.typingModal.err = ""
		}
	case m.promptModal.IsOpen():
		// TODO : Separate this to a utility
		cwdLocation := m.getFocusedFilePanel().Location
		action, cmd = m.promptModal.HandleUpdate(msg, cwdLocation)
		cmd = tea.Batch(cmd, m.applyPromptModalAction(action))
	case m.zoxideModal.IsOpen():
		action, cmd = m.zoxideModal.HandleUpdate(msg)
		cmd = tea.Batch(cmd, m.applyZoxideModalAction(action))
	}
	return cmd
}

// Apply the Action and notify the promptModal
func (m *model) applyPromptModalAction(action common.ModelAction) tea.Cmd {
	successMsg, cmd, actionErr := m.logAndExecuteAction(action)
	if actionErr != nil {
		m.promptModal.HandleSPFActionResults(false, actionErr.Error())
	} else if successMsg != "" {
		m.promptModal.HandleSPFActionResults(true, successMsg)
	}
	return cmd
}

// Utility function to log and execute actions, reducing duplication
func (m *model) logAndExecuteAction(action common.ModelAction) (string, tea.Cmd, error) {
	// Only log actions that aren't NoAction to reduce debug noise
	if _, ok := action.(common.NoAction); !ok {
		slog.Debug("Applying model action", "action", action)
	}

	switch action := action.(type) {
	case common.NoAction:
		return "", nil, nil
	case common.ShellCommandAction:
		// Shell commands are handled separately and don't return here
		return "", m.applyShellCommandAction(action.Command), nil
	case common.SplitPanelAction:
		cmd, err := m.splitPanel()
		return "Panel successfully split", cmd, err
	case common.CDCurrentPanelAction:
		return "Panel directory changed", nil, m.updateCurrentFilePanelDir(action.Location)
	case common.OpenPanelAction:
		cmd, err := m.createNewFilePanelRelativeToCurrent(action.Location)
		return "New panel opened", cmd, err
	default:
		return "", nil, errors.New("unhandled action type")
	}
}

// Apply the Action for zoxide modal (no result notifications needed)
func (m *model) applyZoxideModalAction(action common.ModelAction) tea.Cmd {
	_, cmd, _ := m.logAndExecuteAction(action)
	return cmd
}

// TODO : Move them around to appropriate places
func (m *model) applyShellCommandAction(shellCommand string) tea.Cmd {
	focusPanelDir := m.getFocusedFilePanel().Location

	if remote.IsPath(focusPanelDir) {
		// Runs on the server, without blocking the UI
		reqID := m.nextIoReqCnt()
		return func() tea.Msg {
			retCode, output, err := remote.Exec(focusPanelDir, shellCommand, common.DefaultCommandTimeout)
			return shellResultMsg{BaseMessage: BaseMessage{reqID: reqID}, retCode: retCode, output: output, err: err}
		}
	}

	retCode, output, err := utils.ExecuteCommandInShell(common.DefaultCommandTimeout, focusPanelDir, shellCommand)

	m.promptModal.HandleShellCommandResults(retCode, output)

	if err != nil {
		slog.Error("Command execution failed", "retCode", retCode,
			"error", err, "output", output)
	}
	return nil
}

// shellResultMsg carries the results of a shell command that was run on a remote host
type shellResultMsg struct {
	BaseMessage

	retCode int
	output  string
	err     error
}

func (msg shellResultMsg) ApplyToModel(m *model) tea.Cmd {
	// The command may have changed files
	remote.Invalidate()
	if msg.err != nil {
		slog.Error("Remote command execution failed", "error", msg.err)
		m.promptModal.HandleSPFActionResults(false, msg.err.Error())
		return nil
	}
	m.promptModal.HandleShellCommandResults(msg.retCode, msg.output)
	return nil
}

// Create a new file panel and move focus onto it. All panel-creation goes
// through here, otherwise the sidebar (or processbar/metadata) can stay focused
// next to the new panel and both react to keys. See #1497.
func (m *model) createNewFilePanel(location string) (tea.Cmd, error) {
	return m.focusNewPanel(m.fileModel.CreateNewFilePanel(location))
}

func (m *model) createNewFilePanelAfterCurrent(location string) (tea.Cmd, error) {
	return m.focusNewPanel(m.fileModel.CreateNewFilePanelAfterCurrent(location))
}

func (m *model) focusNewPanel(cmd tea.Cmd, err error) (tea.Cmd, error) {
	if err != nil {
		return cmd, err
	}
	m.focusPanel = nonePanelFocus
	return cmd, nil
}

func (m *model) splitPanel() (tea.Cmd, error) {
	return m.createNewFilePanel(m.getFocusedFilePanel().Location)
}

// Set the directory of all other panels to the focused panel's directory
func (m *model) syncPanelsToCurrentDir() tea.Cmd {
	focusedIdx := m.fileModel.FocusedPanelIndex
	location := m.getFocusedFilePanel().Location
	for i := range m.fileModel.FilePanels {
		if i == focusedIdx {
			continue
		}
		if err := m.fileModel.FilePanels[i].UpdateCurrentFilePanelDir(location); err != nil {
			slog.Error("error while syncing panel directory", "panel", i, "error", err)
		}
	}
	// Panels that were already in this directory are reloaded too
	m.fileModel.UpdateFilePanelsIfNeeded(true)
	return m.fileModel.GetFilePreviewCmd(false)
}

// Opens the directory under the cursor in the panel to the left (delta -1) or
// right (delta 1) of the focused one, creating that panel if it doesn't exist.
// Archives are opened as directories. Does nothing for other files.
func (m *model) openDirInAdjacentPanel(delta int) tea.Cmd {
	panel := m.getFocusedFilePanel()
	item := panel.GetFocusedItem()
	target := item.Location
	// A file stands for the directory that contains it
	if item.Location == "" || (!item.Directory && !archive.IsArchiveName(item.Name)) {
		target = panel.Location
	}
	if target == "" {
		return nil
	}
	cmd, err := m.fileModel.OpenDirInAdjacentPanel(delta, target)
	if err != nil && !errors.Is(err, filemodel.ErrMaximumPanelCount) {
		slog.Error("unexpected error while opening directory in adjacent panel", "error", err)
	}
	return cmd
}

func (m *model) createNewFilePanelRelativeToCurrent(path string) (tea.Cmd, error) {
	currentDir := m.getFocusedFilePanel().Location
	return m.createNewFilePanel(utils.ResolveAbsPath(currentDir, path))
}

// simulates a 'cd' action
func (m *model) updateCurrentFilePanelDir(path string) error {
	panel := m.getFocusedFilePanel()
	err := panel.UpdateCurrentFilePanelDir(path)
	if err == nil {
		// Track the directory change with zoxide
		m.trackDirectoryWithZoxide(panel.Location)
	}
	return err
}

// trackDirectoryWithZoxide adds the directory to zoxide database if zoxide is available and enabled
func (m *model) trackDirectoryWithZoxide(path string) {
	if !common.Config.ZoxideSupport || m.zClient == nil || remote.IsPath(path) {
		return
	}

	err := m.zClient.Add(path)
	if err != nil {
		slog.Debug("Failed to add directory to zoxide", "path", path, "error", err)
	}
}

// Check if there's any processes running in background

// Triggers a warn for confirm quiting
func (m *model) warnModalForQuit() {
	m.notifyModel = notify.New(true, "Confirm to quit superfile",
		"You still have files being processed. Are you sure you want to exit?",
		notify.QuitAction)
}

// Implement View function for bubble tea model to handle visualization.
func (m *model) View() tea.View {
	slog.Debug("model.View() called", "mainPanelHeight", m.mainPanelHeight,
		"footerHeight", m.footerHeight, "fullHeight", m.fullHeight,
		"fullWidth", m.fullWidth, "panelCount", m.fileModel.PanelCount(),
		"singlePanelWidth", m.fileModel.SinglePanelWidth,
		"maxPanels", m.fileModel.MaxFilePanel,
		"sideBarWidth", common.Config.SidebarWidth,
		"firstFilePanelWidth", m.fileModel.FilePanels[0].GetWidth())
	v := tea.NewView(m.viewContent())
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	v.WindowTitle = "superfile"
	return v
}

func (m *model) viewContent() string {
	if !m.firstLoadingComplete {
		return "Loading..."
	}

	// check is the terminal size enough
	if m.fullHeight < common.MinimumHeight || m.fullWidth < common.MinimumWidth {
		return m.terminalSizeWarnRender()
	}
	if m.fileModel.SinglePanelWidth < filepanel.MinWidth {
		return m.terminalSizeWarnAfterFirstRender()
	}

	// Do validations after min size check above. Validations will fail if user give
	// too less size to the terminal program
	if err := m.validateLayout(); err != nil {
		slog.Error("Invalid layout", "error", err)
	}

	return m.updateRenderForOverlay(m.withBookmarksDialog(m.mainComponentsRender()))
}

func (m *model) updateRenderForOverlay(finalRender string) string { //nolint:funlen // dispatcher
	// check if need pop up modal
	if m.spfError.IsOpen() {
		errorModal := m.spfError.Render()
		overlayX := m.fullWidth/common.CenterDivisor - common.ModalWidth/common.CenterDivisor
		overlayY := m.fullHeight/common.CenterDivisor - common.ModalHeight/common.CenterDivisor
		return stringfunction.PlaceOverlay(overlayX, overlayY, errorModal, finalRender)
	}

	if m.helpMenu.IsOpen() {
		helpMenu := m.helpMenu.Render()
		overlayX := m.fullWidth/common.CenterDivisor - m.helpMenu.GetWidth()/common.CenterDivisor
		overlayY := m.fullHeight/common.CenterDivisor - m.helpMenu.GetHeight()/common.CenterDivisor
		return stringfunction.PlaceOverlay(overlayX, overlayY, helpMenu, finalRender)
	}

	if m.promptModal.IsOpen() {
		promptModal := m.promptModalRender()
		overlayX := m.fullWidth/common.CenterDivisor - m.promptModal.GetWidth()/common.CenterDivisor
		overlayY := m.fullHeight/common.CenterDivisor - m.promptModal.GetMaxHeight()/common.CenterDivisor
		return stringfunction.PlaceOverlay(overlayX, overlayY, promptModal, finalRender)
	}

	if m.remoteModal.IsOpen() {
		overlayX := m.fullWidth/common.CenterDivisor - m.remoteModal.GetWidth()/common.CenterDivisor
		overlayY := m.fullHeight/common.CenterDivisor - m.remoteModal.GetHeight()/common.CenterDivisor
		return stringfunction.PlaceOverlay(overlayX, overlayY, m.remoteModal.Render(), finalRender)
	}

	if m.zoxideModal.IsOpen() {
		zoxideModal := m.zoxideModalRender()
		overlayX := m.fullWidth/common.CenterDivisor - m.zoxideModal.GetWidth()/common.CenterDivisor
		overlayY := m.fullHeight/common.CenterDivisor - m.zoxideModal.GetMaxHeight()/common.CenterDivisor
		return stringfunction.PlaceOverlay(overlayX, overlayY, zoxideModal, finalRender)
	}

	if m.regexRename != nil {
		modal, width, height := m.regexRename.render(m.fullWidth - common.BorderPadding)
		overlayX := m.fullWidth/common.CenterDivisor - width/common.CenterDivisor
		overlayY := max(0, m.fullHeight/common.CenterDivisor-height/common.CenterDivisor)
		return stringfunction.PlaceOverlay(overlayX, overlayY, modal, finalRender)
	}

	if m.compress != nil {
		modal, width, height := m.compress.render(m.fullWidth - common.BorderPadding)
		overlayX := m.fullWidth/common.CenterDivisor - width/common.CenterDivisor
		overlayY := max(0, m.fullHeight/common.CenterDivisor-height/common.CenterDivisor)
		return stringfunction.PlaceOverlay(overlayX, overlayY, modal, finalRender)
	}

	if m.passwordPrompt != nil {
		modal, width, height := m.passwordPrompt.render(m.fullWidth - common.BorderPadding)
		overlayX := m.fullWidth/common.CenterDivisor - width/common.CenterDivisor
		overlayY := max(0, m.fullHeight/common.CenterDivisor-height/common.CenterDivisor)
		return stringfunction.PlaceOverlay(overlayX, overlayY, modal, finalRender)
	}

	if m.editorPicker.IsOpen() {
		picker := m.editorPicker.Render()
		overlayX := m.fullWidth/common.CenterDivisor - m.editorPicker.Width/common.CenterDivisor
		overlayY := m.fullHeight/common.CenterDivisor - m.editorPicker.Height/common.CenterDivisor
		return stringfunction.PlaceOverlay(overlayX, overlayY, picker, finalRender)
	}

	if m.sortModal.IsOpen() {
		sortOptions := m.sortModal.Render()
		overlayX := m.fullWidth/common.CenterDivisor - m.sortModal.Width/common.CenterDivisor
		overlayY := m.fullHeight/common.CenterDivisor - m.sortModal.Height/common.CenterDivisor
		return stringfunction.PlaceOverlay(overlayX, overlayY, sortOptions, finalRender)
	}

	if m.firstUse {
		introduceModal := m.introduceModalRender()
		overlayX := m.fullWidth/common.CenterDivisor - m.helpMenu.GetWidth()/common.CenterDivisor
		overlayY := m.fullHeight/common.CenterDivisor - m.helpMenu.GetHeight()/common.CenterDivisor
		return stringfunction.PlaceOverlay(overlayX, overlayY, introduceModal, finalRender)
	}

	if m.typingModal.open {
		typingModal := m.typineModalRender()
		overlayX := m.fullWidth/common.CenterDivisor - common.ModalWidth/common.CenterDivisor
		overlayY := m.fullHeight/common.CenterDivisor - lipgloss.Height(typingModal)/common.CenterDivisor
		return stringfunction.PlaceOverlay(overlayX, overlayY, typingModal, finalRender)
	}

	if m.notifyModel.IsOpen() {
		notifyModal := m.notifyModel.Render(m.fullWidth * notifyWideMaxPercent / percentDivisor)
		overlayX := m.fullWidth/common.CenterDivisor - lipgloss.Width(notifyModal)/common.CenterDivisor
		overlayY := m.fullHeight/common.CenterDivisor - lipgloss.Height(notifyModal)/common.CenterDivisor
		return stringfunction.PlaceOverlay(overlayX, overlayY, notifyModal, finalRender)
	}

	return finalRender
}

// withBookmarksDialog draws the bookmarks dialog in the middle of the screen while it is focused
func (m *model) withBookmarksDialog(base string) string {
	if m.focusPanel != sidebarFocus || m.sidebarModel.Disabled() {
		return base
	}
	dialog := m.sidebarRender()
	overlayX := m.fullWidth/common.CenterDivisor - m.sidebarModel.GetWidth()/common.CenterDivisor
	overlayY := m.fullHeight/common.CenterDivisor - m.sidebarModel.GetHeight()/common.CenterDivisor
	return stringfunction.PlaceOverlay(overlayX, overlayY, dialog, base)
}

func (m *model) mainComponentsRender() string {
	fileModel := m.fileModel.Render()
	mainPanel := fileModel
	if m.sidebarVisible() {
		mainPanel = lipgloss.JoinHorizontal(0, fileModel, m.sidebarRender())
	}

	if !m.toggleFooter {
		return lipgloss.JoinVertical(0, mainPanel, m.pathBarRender())
	}

	processBar := m.processBarRender()
	metaData := m.fileMetaData.Render(m.focusPanel == metadataFocus)
	clipboardBar := m.clipboard.Render(m.focusPanel == clipboardFocus)
	footer := lipgloss.JoinHorizontal(0, processBar, metaData, clipboardBar)
	return lipgloss.JoinVertical(0, mainPanel, footer, m.pathBarRender())
}

func (m *model) pathBarRender() string {
	loc := m.getFocusedFilePanel().Location
	loc = remote.Label(loc)
	path := common.TruncateTextBeginning(loc, m.fullWidth, "...")
	return common.FooterStyle.Width(m.fullWidth).Render(path)
}

// Close superfile application. Cd into the current dir if CdOnQuit on and save
// the path in state direcotory
func (m *model) quitSuperfile(cdOnQuit bool) {
	// Resource cleanup
	if common.Config.Metadata && et != nil {
		_ = et.Close()
	}
	m.fileModel.FilePreview.CleanUp()
	remote.CleanUp()

	m.saveLastPanels()

	// cd on quit
	currentDir := m.getFocusedFilePanel().Location
	if arch, _, ok := archive.Split(currentDir); ok {
		currentDir = filepath.Dir(arch)
	}
	if remote.IsPath(currentDir) {
		// A shell cannot cd to a remote location
		currentDir = m.lastLocalDir()
	}
	variable.SetLastDir(currentDir)

	if cdOnQuit {
		// escape single quote
		currentDir = strings.ReplaceAll(currentDir, "'", "'\\''")
		err := os.WriteFile(variable.LastDirFile, []byte("cd '"+currentDir+"'"), utils.ConfigFilePerm)
		if err != nil {
			slog.Error("Error during writing lastdir file", "error", err)
		}
	}
	m.modelQuitState = quitDone
	slog.Debug("Quitting superfile", "current dir", currentDir)
}

// thread safe. returns current ioReqCnt and increments it.
func (m *model) nextIoReqCnt() int {
	var res = atomic.AddInt32(&m.ioReqCnt, 1)
	return int(res)
}

// lastLocalDir returns the location of the first local panel, or the home directory
func (m *model) lastLocalDir() string {
	for i := range m.fileModel.FilePanels {
		if loc := m.fileModel.FilePanels[i].Location; !remote.IsPath(loc) {
			return loc
		}
	}
	return variable.HomeDir
}

// saveLastPanels persists the panel locations so they can be restored on next start
func (m *model) saveLastPanels() {
	previewOpen := m.fileModel.FilePreview.IsOpen()
	state := lastPanelsState{Focused: m.fileModel.FocusedPanelIndex, PreviewOpen: &previewOpen}
	for i := range m.fileModel.FilePanels {
		// Remote sessions are not restored
		if remote.IsPath(m.fileModel.FilePanels[i].Location) {
			if i <= state.Focused && state.Focused > 0 {
				state.Focused--
			}
			continue
		}
		state.Panels = append(state.Panels, m.fileModel.FilePanels[i].Location)
	}
	if len(state.Panels) == 0 {
		state.Panels = []string{m.lastLocalDir()}
		state.Focused = 0
	}
	data, err := json.Marshal(state)
	if err == nil {
		err = os.WriteFile(variable.LastPanelsFile, data, utils.ConfigFilePerm)
	}
	if err != nil {
		slog.Error("Error during writing last panels file", "error", err)
	}
}

// spinnerTickMsg re-renders the loading spinners
type spinnerTickMsg struct{}

const spinnerTickInterval = 100 * time.Millisecond

// spinnerCmd keeps the UI redrawing while something loads in the background
func (m *model) spinnerCmd() tea.Cmd {
	if m.spinnerTicking ||
		(!remote.AnyLoading() && !m.processBarModel.HasRunningProcesses() && len(m.thumbsBusy) == 0 &&
			!filepanel.DirSizesBusy() && filepanel.DirSizeVersion() == m.dirSizeVersion) {
		return nil
	}
	m.spinnerTicking = true
	return tea.Tick(spinnerTickInterval, func(time.Time) tea.Msg { return spinnerTickMsg{} })
}

const (
	notifyWideMaxPercent = 80
	percentDivisor       = 100
)
