package notify

import (
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/yorukot/superfile/src/internal/common"
)

type Model struct {
	open          bool
	title         string
	content       string
	confirmAction ConfirmActionType
	// wide lets the dialog grow with its left aligned content, up to a limit given at render time
	wide bool
	// noGit hides the git button of the copy path dialog
	noGit bool
	// inArchive adds the button for the path relative to the top of the archive
	inArchive bool
}

func New(open bool, title string, content string, confirmAction ConfirmActionType) Model {
	return Model{
		open:          open,
		title:         title,
		content:       content,
		confirmAction: confirmAction,
	}
}

// SetWide makes the dialog fit its content, which is aligned to the left
func (m *Model) SetWide() {
	m.wide = true
}

func (m *Model) SetNoGit() {
	m.noGit = true
}

func (m *Model) SetInArchive() {
	m.inArchive = true
}

func (m *Model) InArchive() bool {
	return m.inArchive
}

func (m *Model) GetTitle() string {
	return m.title
}

func (m *Model) GetContent() string {
	return m.content
}

func (m *Model) IsOpen() bool {
	return m.open
}

func (m *Model) Open() {
	m.open = true
}

func (m *Model) Close() {
	m.open = false
}

func (m *Model) GetConfirmAction() ConfirmActionType {
	return m.confirmAction
}

// TODO: Remove code duplication with typineModalRender
// maxWidth is the widest the dialog may get when it is wide
func (m *Model) Render(maxWidth int) string {
	var inputKeysText string
	switch m.confirmAction { //nolint:exhaustive // other actions share the default buttons
	case SymlinkAction:
		// Three buttons need a narrower gap than the default to fit in one line
		gap := lipgloss.NewStyle().Background(common.ModalBGColor).Render("  ")
		inputKeysText = common.ModalConfirm.Render(" (r) Relative ") + gap +
			common.ModalConfirm.Render(" (a) Absolute ") + gap + common.ModalCancelInputText
	case OverwriteAction, OverwriteDirAction:
		gap := lipgloss.NewStyle().Background(common.ModalBGColor).Render(" ")
		last := common.ModalCancelInputText
		if m.confirmAction == OverwriteDirAction {
			last = common.ModalConfirm.Render(" (i) Iterate ") + gap + last
		}
		inputKeysText = common.ModalConfirm.Render(" (y) Yes ") + gap +
			common.ModalConfirm.Render(" (Y) All ") + "\n" +
			common.ModalConfirm.Render(" (n) No ") + gap +
			common.ModalConfirm.Render(" (N) None ") + "\n" + last
	case TransferChoiceAction:
		gap := lipgloss.NewStyle().Background(common.ModalBGColor).Render("  ")
		inputKeysText = common.ModalConfirm.Render(" (m) Move ") + gap +
			common.ModalConfirm.Render(" (c) Copy ") + gap + common.ModalCancelInputText
	case CopyPathAction:
		gap := lipgloss.NewStyle().Background(common.ModalBGColor).Render(" ")
		inputKeysText = common.ModalConfirm.Render(" (a) Abs ") + gap +
			common.ModalConfirm.Render(" (n) Name ") + gap +
			common.ModalConfirm.Render(" (f) Full ") + gap
		if m.inArchive {
			inputKeysText += common.ModalConfirm.Render(" (r) Rel ") + gap
		}
		if !m.noGit {
			inputKeysText += common.ModalConfirm.Render(" (g) Git ") + gap
		}
		inputKeysText += common.ModalCancelInputText
	case GitAction:
		inputKeysText = common.ModalCancelInputText
	case NoAction, BulkRenameRetryAction:
		inputKeysText = common.ModalOkayInputText
	default:
		inputKeysText = common.ModalConfirmInputText + common.ModalInputSpacingText + common.ModalCancelInputText
	}
	if m.confirmAction == PermanentDeleteAction {
		return m.renderDanger()
	}
	if m.wide {
		return m.renderWide(inputKeysText, maxWidth)
	}
	body := m.title + "\n\n" + m.content + "\n\n" + inputKeysText
	return common.ModalBorderStyle(max(common.ModalHeight, lipgloss.Height(body)+borderRows), common.ModalWidth).
		Render(body)
}

const (
	dangerAccent = "#e05050"
	dangerButton = "#b03030"
)

// renderDanger draws the confirmation of an irreversible action with a red accent
func (m *Model) renderDanger() string {
	bg := common.ModalBGColor
	title := lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(dangerAccent)).Bold(true)
	confirm := lipgloss.NewStyle().Background(lipgloss.Color(dangerButton)).Foreground(lipgloss.Color("#ffffff"))
	buttons := confirm.Render(" ("+common.Hotkeys.ConfirmTyping[0]+") Delete ") +
		common.ModalInputSpacingText + common.ModalCancelInputText
	return common.ModalBorderStyle(common.ModalHeight, common.ModalWidth).
		BorderForeground(lipgloss.Color(dangerAccent)).
		Render(title.Render(m.title) + "\n\n" + m.content + "\n\n" + buttons)
}

// borderAndPadding is the 2 border and 2 padding columns around the content
const (
	borderAndPadding = 4
	borderRows       = 2
	leftPadding      = 1
	rightPadding     = 1
)

func (m *Model) renderWide(buttons string, maxWidth int) string {
	// 2 columns of border and 2 of padding
	maxInner := max(maxWidth-borderAndPadding-rightPadding, common.ModalWidth)
	inner := common.ModalWidth
	for _, l := range strings.Split(m.content+"\n"+m.title, "\n") {
		inner = max(inner, lipgloss.Width(l))
	}
	inner = min(inner, maxInner)
	line := func(s string, pos lipgloss.Position) string {
		return lipgloss.NewStyle().Width(inner).Align(pos).Background(common.ModalBGColor).
			Foreground(common.ModalFGColor).Render(s)
	}
	body := line(m.title, lipgloss.Center) + "\n" + line("", lipgloss.Left) + "\n" +
		line(
			dimLabels(m.content),
			lipgloss.Left,
		) + "\n" + line("", lipgloss.Left) + "\n" + line(buttons, lipgloss.Center)
	// the style width and height include the border
	return common.ModalBorderStyle(lipgloss.Height(body)+borderRows, inner+borderRows+leftPadding+rightPadding).
		Align(lipgloss.Left, lipgloss.Top).
		PaddingLeft(leftPadding).
		PaddingRight(rightPadding).
		Render(body)
}

// dimLabels dims the "Label:" part of "Label: value" lines and the lines that are only a label
func dimLabels(content string) string {
	dim := lipgloss.NewStyle().Background(common.ModalBGColor).Foreground(common.ModalFGColor)
	// a blended color shows even where the terminal ignores the faint attribute
	if c := common.DimmedColor(common.ModalFGColor, common.ModalBGColor); c != nil {
		dim = dim.Foreground(c)
	} else {
		dim = dim.Faint(true)
	}
	plain := lipgloss.NewStyle().Background(common.ModalBGColor).Foreground(common.ModalFGColor)
	lines := strings.Split(content, "\n")
	// values are aligned in a column
	labelWidth := 0
	for _, l := range lines {
		if label, _, found := strings.Cut(l, ": "); found && !strings.ContainsAny(label, "/ ") {
			labelWidth = max(labelWidth, len(label))
		}
	}
	for i, l := range lines {
		label, rest, found := strings.Cut(l, ": ")
		switch {
		case found && !strings.ContainsAny(label, "/ "):
			lines[i] = dim.Render(label+":") + plain.Render(strings.Repeat(" ", labelWidth-len(label)+1)+rest)
		case strings.HasSuffix(l, ":") && !strings.ContainsAny(l, "/ "):
			lines[i] = dim.Render(l)
		}
	}
	return strings.Join(lines, "\n")
}
