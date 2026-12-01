package internal

import (
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/yorukot/superfile/src/internal/archive"
	"github.com/yorukot/superfile/src/internal/common"
	"github.com/yorukot/superfile/src/internal/ui/processbar"
	"github.com/yorukot/superfile/src/pkg/utils"
)

const passwordPromptWidth = 50

// passwordPrompt asks for the password of an encrypted archive, before it is browsed or extracted
type passwordPrompt struct {
	arch    string
	extract bool
	input   textinput.Model
	err     string
}

// askArchivePassword opens the prompt if the archive is encrypted and its password is not known yet.
// It returns false if the archive can be used right away.
func (m *model) askArchivePassword(arch string, extract bool) bool {
	if !archive.NeedsPassword(arch) {
		return false
	}
	in := common.GeneratePromptTextInput()
	in.SetVirtualCursor(false)
	in.EchoMode = textinput.EchoPassword
	in.Focus()
	m.passwordPrompt = &passwordPrompt{arch: arch, extract: extract, input: in}
	m.firstTextInput = true
	return true
}

func (m *model) passwordPromptKey(msg string) tea.Cmd {
	pp := m.passwordPrompt
	if !slices.Contains(common.Hotkeys.ConfirmTyping, msg) {
		pp.err = ""
	}
	switch {
	case msg == keyEsc:
		m.passwordPrompt = nil
	case slices.Contains(common.Hotkeys.ConfirmTyping, msg):
		if err := archive.CheckPassword(pp.arch, pp.input.Value()); err != nil {
			pp.err = "Wrong password"
			slog.Debug("Archive password check failed", "error", err)
			return nil
		}
		m.passwordPrompt = nil
		if pp.extract {
			return m.extractArchiveCmd(pp.arch, true)
		}
		m.enterArchive(pp.arch)
	}
	return nil
}

func (pp *passwordPrompt) render(maxWidth int) (string, int, int) {
	width := min(passwordPromptWidth, maxWidth)
	inputWidth := width - common.BorderPadding - common.InnerPadding
	var sel common.InputSelection
	lines := []string{
		"",
		common.ModalStyle.Render(common.TruncateText(" "+filepath.Base(pp.arch)+" is encrypted", inputWidth, "...")),
		" " + common.RenderModalInput(&pp.input, true, &sel, inputWidth),
	}
	if pp.err != "" {
		lines = append(lines, common.ProcessErrorStyle.Render(" "+pp.err))
	} else {
		lines = append(lines, "")
	}
	bottom := common.GenerateFooterBorder("Enter: open | Esc: cancel", width-common.BorderPadding)
	title := common.Config.BorderMiddleRight + " Password " + common.Config.BorderMiddleLeft
	top := title + strings.Repeat(common.Config.BorderTop,
		max(0, width-common.BorderPadding-utf8.RuneCountInString(title)))
	out := common.ModalBorderStyleWithEdges(len(lines), width, top, bottom).Render(strings.Join(lines, "\n"))
	return out, width, lipgloss.Height(out)
}

// extractArchiveCmd extracts the archive to a new directory next to it. Encrypted archives are
// extracted by the archive package, that knows the password.
func (m *model) extractArchiveCmd(item string, encrypted bool) tea.Cmd {
	reqID := m.nextIoReqCnt()
	slog.Debug("Submitting Extract file request", "reqID", reqID, "item", item)
	return func() tea.Msg {
		outputDir, err := renameIfDuplicate(common.FileNameWithoutExtension(item))
		if err != nil {
			slog.Error("Error while renaming for duplicates", "error", err)
			return NewExtractOperationMsg(processbar.Failed, reqID)
		}
		if err = os.MkdirAll(outputDir, utils.ExtractedDirMode); err != nil {
			slog.Error("Error while making directory for extracting files", "error", err)
			return NewExtractOperationMsg(processbar.Failed, reqID)
		}
		if encrypted {
			err = extractEncryptedFile(item, outputDir, &m.processBarModel)
		} else {
			err = extractCompressFile(item, outputDir, &m.processBarModel)
		}
		if err != nil {
			slog.Error("Error extract file", "error", err)
			return NewExtractOperationMsg(processbar.Failed, reqID)
		}
		return NewExtractOperationMsg(processbar.Successful, reqID)
	}
}

// updateArchiveDialogInput passes the key to the focused input of the archive dialogs.
// The shown error is cleared in the key handlers.
func (m *model) updateArchiveDialogInput(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	if m.compress != nil {
		in := m.compress.focused()
		if in == nil {
			return nil
		}
		if !m.compress.sel.HandleKey(in, msg) {
			*in, cmd = common.UpdateTextInput(*in, msg)
		}
		return cmd
	}
	m.passwordPrompt.input, cmd = common.UpdateTextInput(m.passwordPrompt.input, msg)
	return cmd
}

// enterArchive browses the archive, after asking for the password if it is encrypted.
// It returns false if the archive cannot be browsed.
func (m *model) enterArchive(arch string) bool {
	if m.askArchivePassword(arch, false) {
		return true
	}
	if err := m.updateCurrentFilePanelDir(arch); err != nil {
		slog.Error("Cannot browse archive", "error", err)
		return false
	}
	return true
}
