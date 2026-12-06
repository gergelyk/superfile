package common

import "slices"

// Theme configuration
type ThemeType struct {
	// Code syntax highlight theme
	CodeSyntaxHighlightTheme string `toml:"code_syntax_highlight"`

	// Border
	FilePanelBorder string `toml:"file_panel_border"`
	SidebarBorder   string `toml:"sidebar_border"`
	FooterBorder    string `toml:"footer_border"`

	// Border Active
	FilePanelBorderActive string `toml:"file_panel_border_active"`
	SidebarBorderActive   string `toml:"sidebar_border_active"`
	FooterBorderActive    string `toml:"footer_border_active"`
	ModalBorderActive     string `toml:"modal_border_active"`

	// Border of the first file panel when it is not focused, a built-in color is used when empty
	FilePanelBorderPrimary string `toml:"file_panel_border_primary"`

	// Background (bg)
	FullScreenBG string `toml:"full_screen_bg"`
	FilePanelBG  string `toml:"file_panel_bg"`
	SidebarBG    string `toml:"sidebar_bg"`
	FooterBG     string `toml:"footer_bg"`
	ModalBG      string `toml:"modal_bg"`

	// Foreground (fg)
	FullScreenFG string `toml:"full_screen_fg"`
	FilePanelFG  string `toml:"file_panel_fg"`
	SidebarFG    string `toml:"sidebar_fg"`
	FooterFG     string `toml:"footer_fg"`
	ModalFG      string `toml:"modal_fg"`

	// Special Color
	Cursor  string `toml:"cursor"`
	Correct string `toml:"correct"`
	Error   string `toml:"error"`
	Hint    string `toml:"hint"`
	Cancel  string `toml:"cancel"`
	// Note: this is linked with `RequiredGradientColorCount` constant
	GradientColor      []string `toml:"gradient_color"`
	DirectoryIconColor string   `toml:"directory_icon_color"`

	// File Panel Special Items
	FilePanelTopDirectoryIcon string `toml:"file_panel_top_directory_icon"`
	FilePanelTopPath          string `toml:"file_panel_top_path"`
	FilePanelItemSelectedFG   string `toml:"file_panel_item_selected_fg"`
	FilePanelItemSelectedBG   string `toml:"file_panel_item_selected_bg"`

	// File name colors by file type. Empty values fall back to built-in defaults
	// (file_panel_fg for FilePanelFileFG).
	FilePanelDirFG         string `toml:"file_panel_dir_fg"`
	FilePanelSymlinkFG     string `toml:"file_panel_symlink_fg"`
	FilePanelSpecialFileFG string `toml:"file_panel_special_file_fg"`
	FilePanelExecutableFG  string `toml:"file_panel_executable_fg"`
	FilePanelFileFG        string `toml:"file_panel_file_fg"`

	// Sidebar Special Items
	SidebarTitle          string `toml:"sidebar_title"`
	SidebarItemSelectedFG string `toml:"sidebar_item_selected_fg"`
	SidebarItemSelectedBG string `toml:"sidebar_item_selected_bg"`
	SidebarDivider        string `toml:"sidebar_divider"`

	// Modal Special Items
	ModalCancelFG  string `toml:"modal_cancel_fg"`
	ModalCancelBG  string `toml:"modal_cancel_bg"`
	ModalConfirmFG string `toml:"modal_confirm_fg"`
	ModalConfirmBG string `toml:"modal_confirm_bg"`

	HelpMenuHotkey string `toml:"help_menu_hotkey"`
	HelpMenuTitle  string `toml:"help_menu_title"`
}

// FileTypeConfig is a group of file extensions with the editors to open them with
type FileTypeConfig struct {
	Extensions []string `toml:"extensions"`
	Editors    []string `toml:"editors"`
}

// Configuration settings
type ConfigType struct {
	Theme string `toml:"theme" comment:"More details are at https://superfile.dev/configure/superfile-config/\nchange your theme"`

	Editor    string   `toml:"editor"     comment:"\nThe editor files will be opened with. (Leave blank to use the EDITOR environment variable)."`
	DirEditor string   `toml:"dir_editor" comment:"\nThe editor directories will be opened with. (Leave blank to use the default editors)."`
	Editors   []string `toml:"editors"    comment:"\nExternal (GUI) editors for E / F4, used for text files that have no matching file type. Each entry is a command, optionally with arguments. Special entries: \"terminal\" (editor / $EDITOR) and \"default\" (system default application, always offered last)."`
	// The table (map) for editor by file extension
	// File types with their own editor lists
	FileTypes        map[string]FileTypeConfig `toml:"file_types" comment:"\nFile types with their own editor lists for E / F4. The first file type that has the extension is used."`
	DiffTool         string                    `toml:"diff_tool" comment:"\nExternal tool used by i and g D to compare 2 or 3 files or directories. It gets the paths as arguments (default: kdiff3)."`
	DiffToolTerminal bool                      `toml:"diff_tool_terminal" comment:"\nSet to true when the diff tool runs in the terminal (for example vimdiff)."`
	OpenWith         map[string]string         `toml:"open_with" comment:"\nCustom open commands by file extension."`

	AutoCheckUpdate        bool   `toml:"auto_check_update"         comment:"\nAuto check for update"`
	TerminalShell          string `toml:"terminal_shell"            comment:"\nShell (with arguments) run in the built-in terminal. Empty means the SHELL environment variable, or sh."`
	TerminalCdCommand      string `toml:"terminal_cd_command"       comment:"\nCommand typed into the shell to change its directory, {path} is replaced with the quoted directory. A leading space keeps the command out of the history in most shells."`
	TerminalCdOnOpen       bool   `toml:"terminal_cd_on_open"       comment:"\nWhen true, a cd to the directory of the active file panel is typed into the shell every time the built-in terminal is opened."`
	TerminalCdShell        bool   `toml:"terminal_cd_shell"         comment:"\nWhen true, superfile types a cd into the shell of the built-in terminal to follow the file panel: at the start of the shell and when the terminal is opened in another directory. When false, superfile never changes the directory of the shell."`
	TerminalFollowOnEnter  bool   `toml:"terminal_follow_on_enter"  comment:"\nWhen true, the directory of the shell is checked after every command (Enter) and the file panel follows it."`
	TerminalFollowOnTimer  bool   `toml:"terminal_follow_on_timer"  comment:"\nWhen true, the directory of the shell is checked periodically (see terminal_cwd_poll_seconds) and the file panel follows it."`
	ShellIntegration       bool   `toml:"shell_integration"         comment:"\nWhen true, the file panel and the shell of the built-in terminal are linked through named pipes that the shell makes. The shell reports its pid in the pipe that replaces {SPF_SHELL_DETAILS} in terminal_shell."`
	ShellCdInp             string `toml:"shell_cd_inp"              comment:"\nPipe where superfile writes the directory of the file panel, one path per line. {SHELL_PID} is replaced with the pid of the shell. A relative path is in the temporary directory. Empty turns it off."`
	ShellCdOut             string `toml:"shell_cd_out"              comment:"\nPipe where the shell writes its directory, one path per line, and the file panel goes there. {SHELL_PID} is replaced with the pid of the shell. A relative path is in the temporary directory. Empty turns it off."`
	TerminalCwdPollSeconds int    `toml:"terminal_cwd_poll_seconds" comment:"\nHow often (in seconds) the directory of the shell in the built-in terminal is checked, to follow it in the file panel. 0 turns the periodic check off, the directory is still checked after Enter."`
	CdOnQuit               bool   `toml:"cd_on_quit"                comment:"\nCd on quit (For more details, please check out https://superfile.dev/configure/superfile-config/#cd_on_quit)"`
	DefaultOpenFilePreview bool   `toml:"default_open_file_preview" comment:"\nWhether to open file preview automatically every time superfile is opened."`
	ShowImagePreview       bool   `toml:"show_image_preview"        comment:"\nWhether to show image preview."`
	ShowPanelFooterInfo    bool   `toml:"show_panel_footer_info"    comment:"\nWhether to show additional footer info for file panel."`
	DefaultDirectory       string `toml:"default_directory"         comment:"\nThe path of the first file panel when superfile is opened."`
	FileSizeUseSI          bool   `toml:"file_size_use_si"          comment:"\nDisplay file sizes using powers of 1000 (kB, MB, GB) instead of powers of 1024 (KiB, MiB, GiB)."`
	DefaultSortType        int    `toml:"default_sort_type"         comment:"\nDefault sort type (0: Name, 1: Size, 2: Date Modified, 3: Suffix, 4: Natural, 5: Date Created, 6: Size (apparent, with dirs), 7: Size (on disk), 8: Size (on disk, with dirs))."`
	SortOrderReversed      bool   `toml:"sort_order_reversed"       comment:"\nDefault sort order (false: Ascending, true: Descending)."`
	CaseSensitiveSort      bool   `toml:"case_sensitive_sort"       comment:"\nCase sensitive sort by name (capital \"B\" comes before \"a\" if true)."`
	RememberCursorPosition bool   `toml:"remember_cursor_position"  comment:"\nWhen entering a directory visited before, put the cursor where it was (true) or on the first item (false). Going to the parent directory always selects the directory left."`
	ShowParentDirItem      bool   `toml:"show_parent_dir_item"      comment:"\nShow the parent directory (..) as the first item of the file panel (local directories only)."`
	ShellCloseOnSuccess    bool   `toml:"shell_close_on_success"    comment:"\nWhether to close the shell on successful command execution."`
	Debug                  bool   `toml:"debug"                     comment:"\nWhether to enable debug mode."`
	// IgnoreMissingFields controls whether warnings about missing TOML fields are suppressed.
	IgnoreMissingFields   bool `toml:"ignore_missing_fields"    comment:"\nWhether to ignore warnings about missing fields in the config file."`
	PageScrollSize        int  `toml:"page_scroll_size"         comment:"\nNumber of lines to scroll for PgUp/PgDown keys (0: full page, default behavior)."`
	JumpScrollSize        int  `toml:"jump_scroll_size"         comment:"\nNumber of items the cursor jumps by in a file panel with the list_jump_up/list_jump_down keys (default: 5)."`
	FilePanelExtraColumns int  `toml:"file_panel_extra_columns" comment:"\nCount of extra columns in file panel in addition to file name. When option equal 0 then feature is disabled."`
	FilePanelNamePercent  int  `toml:"file_panel_name_percent"  comment:"\nPercentage of file panel width allocated to file names (25-100). Higher values give more space to names, less to extra columns."`

	Nerdfont                bool     `toml:"nerdfont"                   comment:"\n================   Style =================\n\n If you don't have or don't want Nerdfont installed you can turn this off"`
	ShowSelectIcons         bool     `toml:"show_select_icons"          comment:"\nShow checkbox icons in select mode (requires nerdfont)"`
	TransparentBackground   bool     `toml:"transparent_background"     comment:"\nSet transparent background or not (this only work when your terminal background is transparent)"`
	FilePreviewWidth        int      `toml:"file_preview_width"         comment:"\nFile preview width allow '0' (this mean same as file panel),'x' x must be less than 10 and greater than 1 (This means that the width of the file preview will be one xth of the total width.)"`
	EnableFilePreviewBorder bool     `toml:"enable_file_preview_border" comment:"\nEnable border around the file preview panel (default: true)"`
	CodePreviewer           string   `toml:"code_previewer"             comment:"\nWhether to use the builtin syntax highlighting with chroma or use bat. Values: \"\" for builtin chroma, \"bat\" for bat"`
	SidebarWidth            int      `toml:"sidebar_width"              comment:"\nBookmarks are shown in a dialog of fixed width. Input 0 to disable bookmarks, otherwise any value in the range of 5-20 enables them."`
	AutoHideSidebar         bool     `toml:"auto_hide_sidebar"          comment:"\nNot used. Bookmarks are shown in a dialog only while they are focused."`
	SidebarSections         []string `toml:"sidebar_sections"           comment:"\nOrder of sidebar sections (valid values: \"home\", \"pinned\", \"remote\", \"docker\", \"disks\").\nOnly sections included in this list will be displayed."`

	BorderTop         string `toml:"border_top"          comment:"\nBorder style"`
	BorderBottom      string `toml:"border_bottom"`
	BorderLeft        string `toml:"border_left"`
	BorderRight       string `toml:"border_right"`
	BorderTopLeft     string `toml:"border_top_left"`
	BorderTopRight    string `toml:"border_top_right"`
	BorderBottomLeft  string `toml:"border_bottom_left"`
	BorderBottomRight string `toml:"border_bottom_right"`
	BorderMiddleLeft  string `toml:"border_middle_left"`
	BorderMiddleRight string `toml:"border_middle_right"`

	Metadata          bool `toml:"metadata"            comment:"\n==========PLUGINS========== #\nPlugins means that you need to install some external dependencies to use them.\n\nShow more detailed metadata, please install exiftool before enabling this plugin!"`
	EnableMD5Checksum bool `toml:"enable_md5_checksum" comment:"Enable MD5 checksum generation for files"`
	ZoxideSupport     bool `toml:"zoxide_support"      comment:"Zoxide support for the fast navigation"`

	RemoteCacheSeconds int `toml:"remote_cache_seconds" comment:"\nRemote (ssh) directories are shown from cache and re-read in the background when the cached copy is older than this many seconds (0 = always re-read)"`
}

// GetIgnoreMissingFields reports whether warnings about missing TOML fields should be ignored.
func (c *ConfigType) GetIgnoreMissingFields() bool {
	return c.IgnoreMissingFields
}

type HotkeysType struct {
	Confirm []string `toml:"confirm" comment:"=================================================================================================\nGlobal hotkeys (cannot conflict with other hotkeys)"`
	Quit    []string `toml:"quit"`
	CdQuit  []string `toml:"cd_quit"`

	// movement
	ListUp       []string `toml:"list_up"   comment:"movement"`
	ListDown     []string `toml:"list_down"`
	PageUp       []string `toml:"page_up"`
	ListJumpUp   []string `toml:"list_jump_up"`
	ListJumpDown []string `toml:"list_jump_down"`
	PageDown     []string `toml:"page_down"`

	CloseFilePanel         []string `toml:"close_file_panel"          comment:"file panel control"`
	CloseOtherPanels       []string `toml:"close_other_panels"`
	CreateNewFilePanel     []string `toml:"create_new_file_panel"`
	SplitFilePanel         []string `toml:"split_file_panel"`
	SyncPanelsToCurrentDir []string `toml:"sync_panels_to_current_dir"`
	OpenDirInLeftPanel     []string `toml:"open_dir_in_left_panel"`
	OpenDirInRightPanel    []string `toml:"open_dir_in_right_panel"`
	NextFilePanel          []string `toml:"next_file_panel"`
	PreviousFilePanel      []string `toml:"previous_file_panel"`
	ToggleFilePreviewPanel []string `toml:"toggle_file_preview_panel"`
	OpenSortOptionsMenu    []string `toml:"open_sort_options_menu"`
	ToggleReverseSort      []string `toml:"toggle_reverse_sort"`

	FocusOnProcessBar []string `toml:"focus_on_process_bar" comment:"change focus"`
	FocusOnSidebar    []string `toml:"focus_on_sidebar"`
	FocusOnMetaData   []string `toml:"focus_on_metadata"`
	FocusOnClipboard  []string `toml:"focus_on_clipboard"`
	GitMenu           []string `toml:"git_menu"`

	FilePanelItemCreate     []string `toml:"file_panel_item_create" comment:"create file/directory and rename "`
	FilePanelDirCreate      []string `toml:"file_panel_dir_create"`
	FilePanelItemRename     []string `toml:"file_panel_item_rename"`
	FilePanelItemRenameCase []string `toml:"file_panel_item_rename_case"`

	CopyItems              []string `toml:"copy_items"               comment:"file operate"`
	PasteItems             []string `toml:"paste_items"`
	CutItems               []string `toml:"cut_items"`
	AddToClipboard         []string `toml:"add_to_clipboard"`
	RemoveFromClipboard    []string `toml:"remove_from_clipboard"`
	DeleteItems            []string `toml:"delete_items"`
	PermanentlyDeleteItems []string `toml:"permanently_delete_items"`
	CopyToNextPanel        []string `toml:"copy_to_next_panel"`
	MoveToNextPanel        []string `toml:"move_to_next_panel"`

	ExtractFile  []string `toml:"extract_file"  comment:"compress and extract"`
	CompressFile []string `toml:"compress_file"`
	BackupItem   []string `toml:"backup_item"`

	OpenFileWithEditor             []string `toml:"open_file_with_editor"              comment:"editor"`
	OpenCurrentDirectoryWithEditor []string `toml:"open_current_directory_with_editor"`
	ServeHTML                      []string `toml:"serve_html"`
	ViewFile                       []string `toml:"view_file"`
	OpenWithEditor                 []string `toml:"open_with_editor"`
	ChooseColumnProperty           []string `toml:"choose_column_property"`
	GenerateProducts               []string `toml:"generate_products"`
	GenerateThumbnails             []string `toml:"generate_thumbnails"`
	OpenDocker                     []string `toml:"open_docker"`
	RestoreTrash                   []string `toml:"restore_trash"`
	ShowExif                       []string `toml:"show_exif"`
	DiffFiles                      []string `toml:"diff_files"`
	DiffFilesTerminal              []string `toml:"diff_files_terminal"`
	FilterPanel                    []string `toml:"filter_panel"`
	ClearFilter                    []string `toml:"clear_filter"`
	ToggleGitIgnored               []string `toml:"toggle_git_ignored"`
	VerifyFile                     []string `toml:"verify_file"`

	PinnedDirectory []string `toml:"pinned_directory"  comment:"other"`
	ToggleDotFile   []string `toml:"toggle_dot_file"`
	CreateSymlink   []string `toml:"create_symlink"`
	ToggleSuffixes  []string `toml:"toggle_suffixes"`
	OpenHelpMenu    []string `toml:"open_help_menu"`
	OpenKeyboardMap []string `toml:"open_keyboard_map"`
	OpenSPFPrompt   []string `toml:"open_spf_prompt"`
	OpenZoxide      []string `toml:"open_zoxide"`
	OpenRemote      []string `toml:"open_remote"`
	Refresh         []string `toml:"refresh"`

	CopyPath []string `toml:"copy_path"`

	ToggleFooter        []string `toml:"toggle_footer"`
	ToggleTerminal      []string `toml:"toggle_terminal"`
	ToggleTerminalLarge []string `toml:"toggle_terminal_large"`
	TerminalToFiles     []string `toml:"terminal_to_files"`

	ConfirmTyping []string `toml:"confirm_typing" comment:"=================================================================================================\nTyping hotkeys (can conflict with all hotkeys)"`
	CancelTyping  []string `toml:"cancel_typing"`

	ParentDirectory []string `toml:"parent_directory" comment:"=================================================================================================\nNormal mode hotkeys (can conflict with other modes, cannot conflict with global hotkeys)"`
	HomeDirectory   []string `toml:"home_directory"`
	SearchBar       []string `toml:"search_bar"`

	FilePanelSelectModeItemsSelectDown []string `toml:"file_panel_select_mode_items_select_down" comment:"=================================================================================================\nSelect mode hotkeys (can conflict with other modes, cannot conflict with global hotkeys)"`
	FilePanelSelectModeItemsSelectUp   []string `toml:"file_panel_select_mode_items_select_up"`
	FilePanelSelectAllItem             []string `toml:"file_panel_select_all_items"`
	FilePanelToggleSelectItem          []string `toml:"file_panel_toggle_select_item"`
	FilePanelToggleSelectItemNext      []string `toml:"file_panel_toggle_select_item_next"`
}

// QuitKeys returns every key that quits superfile. They also cancel modals.
// CdQuit comes first so that it is the one shown in modal labels.
func (h HotkeysType) QuitKeys() []string {
	return append(slices.Clone(h.CdQuit), h.Quit...)
}
