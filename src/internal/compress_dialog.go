package internal

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/yorukot/superfile/src/internal/common"
	"github.com/yorukot/superfile/src/internal/ui/notify"
	"github.com/yorukot/superfile/src/internal/ui/processbar"
)

const (
	compressDialogWidth = 60
	keyEsc              = "esc"
	keyLeft             = "left"
	keyRight            = "right"
)

const (
	fieldName = iota
	fieldTopDir
	fieldLevel
	fieldPassword
)

// compressDialog is the dialog for creating an archive: name, format, level, password
type compressDialog struct {
	dir      string
	sources  []string
	name     textinput.Model
	sel      common.InputSelection
	password textinput.Model
	format   archiveFormat
	level    int
	topDir   bool
	field    int
	err      string
}

func (m *model) getCompressSelectedFilesCmd() tea.Cmd {
	panel := m.getFocusedFilePanel()
	if m.rejectRemote("Cannot compress") || panel.Empty() {
		return nil
	}
	var sources []string
	if panel.SelectedCount() == 0 {
		sources = append(sources, panel.GetFocusedItem().Location)
	} else {
		sources = panel.GetSelectedLocationsSortedAsVisible()
	}
	d := &compressDialog{dir: panel.Location, sources: sources, format: formatZip, level: defaultZipLevel}
	d.topDir = len(sources) > 1
	d.name = common.GeneratePromptTextInput()
	d.name.SetVirtualCursor(false)
	d.name.Placeholder = "name of the archive"
	d.name.SetValue(defaultArchiveName(panel.Location, d.format))
	d.name.Focus()
	d.sel.End = renameSelectionEnd(d.name.Value(), false)
	d.sel.Active = true
	d.name.SetCursor(d.sel.End)
	d.password = common.GeneratePromptTextInput()
	d.password.SetVirtualCursor(false)
	d.password.EchoMode = textinput.EchoPassword
	d.password.Placeholder = "empty: no password"
	m.compress = d
	m.firstTextInput = true
	return nil
}

// defaultArchiveName is the name of the directory with the suffix of the format
func defaultArchiveName(dir string, f archiveFormat) string {
	name := filepath.Base(dir)
	if name == "." || name == string(filepath.Separator) {
		name = "archive"
	}
	return name + f.suffix()
}

// fields returns the fields that apply to the current format
func (d *compressDialog) fields() []int {
	fs := []int{fieldName, fieldTopDir}
	if d.format.hasLevel() {
		fs = append(fs, fieldLevel)
	}
	if d.format.hasPassword() {
		fs = append(fs, fieldPassword)
	}
	return fs
}

func (d *compressDialog) focused() *textinput.Model {
	switch d.field {
	case fieldName:
		return &d.name
	case fieldPassword:
		return &d.password
	}
	return nil
}

func (d *compressDialog) moveField(delta int) {
	if in := d.focused(); in != nil {
		in.Blur()
	}
	fs := d.fields()
	i := slices.Index(fs, d.field)
	d.field = fs[(i+delta+len(fs))%len(fs)]
	if in := d.focused(); in != nil {
		in.Focus()
		d.sel.SelectAll(in)
	}
}

// setFormat changes the format, with the suffix of the name and the default level
func (d *compressDialog) setFormat(f archiveFormat) {
	name := d.name.Value()
	for i := range archiveFormatCount {
		if suffix := i.suffix(); strings.HasSuffix(strings.ToLower(name), suffix) {
			name = name[:len(name)-len(suffix)]
			break
		}
	}
	d.format = f
	d.level = defaultCompressOptions(f).level
	d.name.SetValue(name + f.suffix())
	d.sel.Active = false
	d.err = ""
}

func (d *compressDialog) cycleFormat(delta int) {
	d.setFormat((d.format + archiveFormat(delta) + archiveFormatCount) % archiveFormatCount)
	if !slices.Contains(d.fields(), d.field) {
		d.field = fieldName
		d.name.Focus()
	}
}

func (d *compressDialog) options() compressOptions {
	o := compressOptions{format: d.format, level: d.level}
	if d.format.hasPassword() {
		o.password = d.password.Value()
	}
	return o
}

func (m *model) compressKey(msg string) tea.Cmd {
	d := m.compress
	if !slices.Contains(common.Hotkeys.ConfirmTyping, msg) {
		d.err = ""
	}
	switch {
	case msg == keyEsc:
		m.compress = nil
	case msg == "tab", msg == "down": //nolint:goconst // key name literal
		d.moveField(1)
	case msg == "shift+tab", msg == "up":
		d.moveField(-1)
	case msg == "ctrl+t":
		d.cycleFormat(1)
	case d.field == fieldLevel && (msg == keyLeft || msg == keyRight):
		d.level = min(maxCompressLevel, max(0, d.level+map[string]int{keyLeft: -1, keyRight: 1}[msg]))
	case d.field == fieldTopDir && isSpaceKey(msg):
		d.topDir = !d.topDir
	case slices.Contains(common.Hotkeys.ConfirmTyping, msg):
		return m.confirmCompress()
	}
	return nil
}

// confirmCompress checks the name. If it is not usable, the dialog stays open with the reason shown.
// Otherwise the archive is created.
func (m *model) confirmCompress() tea.Cmd {
	d := m.compress
	name := strings.TrimSpace(d.name.Value())
	if !strings.HasSuffix(strings.ToLower(name), d.format.suffix()) {
		name += d.format.suffix()
	}
	if err := checkArchiveName(d.dir, name, d.format); err != nil {
		d.err = err.Error()
		return nil
	}
	if d.format == format7z {
		if _, err := find7z(); err != nil {
			d.err = err.Error()
			return nil
		}
	}
	topDir := ""
	if d.topDir {
		topDir = name[:len(name)-len(d.format.suffix())]
	}
	sources, opts := d.sources, d.options()
	target := filepath.Join(d.dir, name)
	m.compress = nil

	reqID := m.nextIoReqCnt()
	return func() tea.Msg {
		totalFiles, err := validateCompressOperation(sources)
		if err != nil {
			return NewNotifyModalMsg(notify.New(true, "Invalid file/dir to compress", err.Error(), notify.NoAction),
				reqID)
		}
		if err := createArchive(sources, totalFiles, target, topDir, opts, &m.processBarModel); err != nil {
			slog.Error("Error in creating the archive", "error", err)
			return NewCompressOperationMsg(processbar.Failed, reqID, target)
		}
		return NewCompressOperationMsg(processbar.Successful, reqID, target)
	}
}

func checkArchiveName(dir, name string, f archiveFormat) error {
	switch {
	case name == "" || name == f.suffix():
		return errors.New("name cannot be empty")
	case strings.ContainsAny(name, "/"+string(filepath.Separator)) || name == "." || name == "..":
		return errors.New("name cannot contain a path separator")
	}
	if _, err := os.Lstat(filepath.Join(dir, name)); err == nil {
		return errors.New("already exists: " + name)
	} else if !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (d *compressDialog) render(maxWidth int) (string, int, int) {
	width := min(compressDialogWidth, maxWidth)
	const labelWidth = len(" Password  ")
	inputWidth := width - common.BorderPadding - labelWidth - 1
	disabled := common.ModalStyle.Faint(true)
	label := func(f int, text string) string {
		style := common.ModalStyle
		switch {
		case !slices.Contains(d.fields(), f):
			style = disabled
		case d.field == f:
			style = common.ModalTitleStyle
		}
		return style.Render(fmt.Sprintf(" %-*s", labelWidth-1, text))
	}
	var lines []string
	lines = append(lines, "")
	lines = append(lines, label(fieldName, "Name")+
		common.RenderModalInput(&d.name, d.field == fieldName, &d.sel, inputWidth))
	box := "[ ]"
	if d.topDir {
		box = "[x]"
	}
	lines = append(lines, label(fieldTopDir, box+" Create top directory"))
	levelText := "not supported by " + d.format.String()
	levelStyle := disabled
	if d.format.hasLevel() {
		bar := strings.Repeat("#", d.level) + strings.Repeat(".", maxCompressLevel-d.level)
		levelText = fmt.Sprintf("%s %d", bar, d.level)
		if d.level == 0 {
			levelText += " (no compression)"
		}
		levelStyle = common.ModalStyle
	}
	lines = append(lines, label(fieldLevel, "Level")+levelStyle.Render(levelText))
	if d.format.hasPassword() {
		var empty common.InputSelection
		lines = append(lines, label(fieldPassword, "Password")+
			common.RenderModalInput(&d.password, d.field == fieldPassword, &empty, inputWidth))
	} else {
		lines = append(lines, label(fieldPassword, "Password")+
			disabled.Render("not supported by "+d.format.String()))
	}
	lines = append(lines, "")
	switch {
	case d.err != "":
		lines = append(lines,
			common.ProcessErrorStyle.Render(common.TruncateText(" "+d.err, width-common.BorderPadding, "...")))
	case d.format == format7z && d.password.Value() != "":
		lines = append(lines, common.ModalStyle.Render(" Names are encrypted too"))
	case d.format == formatZip && d.password.Value() != "":
		lines = append(lines, common.ModalStyle.Render(" Level is not used with a password"))
	default:
		lines = append(lines, "")
	}
	bottom := common.GenerateFooterBorder(
		"Tab: next | Ctrl+T: format | Enter: create", width-common.BorderPadding)
	out := common.ModalBorderStyleWithEdges(len(lines), width, "", bottom).Render(strings.Join(lines, "\n"))
	// lipgloss cannot take styled text in a border edge, so the top line is replaced after rendering
	rows := strings.Split(out, "\n")
	rows[0] = d.renderTopBar(width)
	out = strings.Join(rows, "\n")
	return out, width, lipgloss.Height(out)
}

// renderTopBar draws the top border with the formats, the selected one is highlighted
func (d *compressDialog) renderTopBar(width int) string {
	border := common.GenerateBorder()
	edge := lipgloss.NewStyle().Foreground(common.ModalBorderActiveColor).Background(common.ModalBGColor)
	title := common.Config.BorderMiddleRight + " Create archive " + common.Config.BorderMiddleLeft
	var chips strings.Builder
	plainLen := utf8.RuneCountInString(title)
	for i := range archiveFormatCount {
		text := " " + i.String() + " "
		if i == d.format {
			text = " ● " + i.String() + " "
		}
		plainLen += utf8.RuneCountInString(text) + 1
		if i == d.format {
			chips.WriteString(common.ModalConfirm.Bold(true).Render(text))
		} else {
			chips.WriteString(common.ModalInputStyle(false).Render(text))
		}
		chips.WriteString(edge.Render(" "))
	}
	fill := strings.Repeat(common.Config.BorderTop, max(0, width-common.BorderPadding-plainLen))
	return edge.Render(border.TopLeft+title) + chips.String() + edge.Render(fill+border.TopRight)
}
