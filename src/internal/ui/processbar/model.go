package processbar

import (
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/yorukot/superfile/src/internal/common"
	"github.com/yorukot/superfile/src/internal/ui"
)

// Model for process bar internal
type Model struct {
	renderIndex int
	cursor      int

	// Including borders
	height int
	width  int

	// TODO: Fix this. No mechanism to remove completed processes from memory
	// processes map grows indefinitely
	// Maybe, TTL or cleanup mechanism for successful/failed processes
	processes map[string]Process
	msgChan   chan UpdateMsg
	reqCnt    int
	cancels   *cancelSet
}

func New() Model {
	return NewModelWithOptions(minWidth, minHeight)
}

// Note: We should considering our internal models, they
// should be returning pointer object, and implement tea.Model
func NewModelWithOptions(width int, height int) Model {
	m := Model{
		renderIndex: 0,
		cursor:      0,
		processes:   make(map[string]Process),
		msgChan:     make(chan UpdateMsg, msgChannelSize),
		reqCnt:      0,
		cancels:     &cancelSet{requested: make(map[string]struct{})},
	}
	m.SetDimensions(width, height)
	return m
}

func (m *Model) SetDimensions(width int, height int) {
	if width < minWidth {
		slog.Warn("Invalid width, using minimum", "provided", width, "minimum", minWidth)
		width = minWidth
	}
	if height < minHeight {
		slog.Warn("Invalid height, using minimum", "provided", height, "minimum", minHeight)
		height = minHeight
	}
	m.width = width
	m.height = height
}

func (m *Model) AddProcess(p Process) error {
	if _, ok := m.processes[p.ID]; ok {
		return &ProcessAlreadyExistsError{id: p.ID}
	}
	m.processes[p.ID] = p
	return nil
}

func (m *Model) AddOrUpdateProcess(p Process) {
	m.processes[p.ID] = p
}

func (m *Model) UpdateExistingProcess(p Process) error {
	if _, ok := m.processes[p.ID]; !ok {
		return &NoProcessFoundError{id: p.ID}
	}
	m.processes[p.ID] = p
	return nil
}

func (m *Model) GetByID(id string) (Process, bool) {
	p, ok := m.processes[id]
	return p, ok
}

func (m *Model) HasRunningProcesses() bool {
	for _, data := range m.processes {
		if data.State == InOperation && data.Done != data.Total {
			return true
		}
	}
	return false
}

const spinnerFrames = "⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏"

const spinnerFrameMs = 100

func spinnerFrame() string {
	frames := []rune(spinnerFrames)
	return string(frames[int(time.Now().UnixMilli()/spinnerFrameMs)%len(frames)])
}

func (m *Model) Render(processBarFocused bool) string {
	title := "Processes"
	if m.HasRunningProcesses() {
		title += " " + spinnerFrame()
	}
	r := ui.ProcessBarRenderer(m.height, m.width, processBarFocused, title)
	if !m.isValid() {
		slog.Error("processBar in invalid state", "render", m.renderIndex,
			"cursor", m.cursor, "Height", m.height)
		r.AddLines("Invalid state")
		return r.Render()
	}
	if m.cntProcesses() == 0 {
		r.AddLines("", " "+common.ProcessBarNoneText)
		return r.Render()
	}

	r.SetBorderInfoItems(m.cancelHint(), fmt.Sprintf("%d/%d", m.cursor+1, m.cntProcesses()))

	processes := m.getSortedProcesses()
	for i := m.renderIndex; i < len(processes) && i < m.renderIndex+m.cntRenderableProcess(); i++ {
		curProcess := processes[i]
		cursor := common.FooterCursorStyle.Render("  ")
		if i == m.cursor {
			cursor = common.FooterCursorStyle.Render("┃ ")
		}
		r.AddLines(cursor + common.FooterStyle.Render(
			common.TruncateText(curProcess.GetDisplayName(), m.viewWidth()-rowPrefixWidth-processNameTruncatePadding,
				"...")+" ") + curProcess.State.Icon() +
			common.FooterStyle.Faint(true).Render(fmt.Sprintf(" %3d%%", curProcess.Percent())))
	}

	return r.Render()
}

// cancelHint is shown on the bottom border, like "ctrl+x: cancel"
func (m *Model) cancelHint() string {
	keys := slices.DeleteFunc(slices.Clone(common.Hotkeys.CutItems), func(k string) bool { return k == "" })
	return strings.Join(keys, "/") + ": cancel"
}
