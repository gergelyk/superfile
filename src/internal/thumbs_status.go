package internal

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/yorukot/superfile/src/internal/ui/filepanel"
	"github.com/yorukot/superfile/src/pkg/thumbs"
)

const thumbInfoRefresh = 3 * time.Second

type thumbInfoEntry struct {
	state   filepanel.ThumbnailState
	fetched time.Time
	loading bool
}

// thumbInfoMsg carries the state of the thumbnails of a directory
type thumbInfoMsg struct {
	BaseMessage

	dir   string
	state filepanel.ThumbnailState
}

func (msg thumbInfoMsg) ApplyToModel(m *model) tea.Cmd {
	m.thumbInfos[msg.dir] = thumbInfoEntry{state: msg.state, fetched: time.Now()}
	return nil
}

func thumbInfoCmd(reqID int, dir string) tea.Cmd {
	return func() tea.Msg {
		state := filepanel.ThumbnailsNone
		if exists, upToDate := thumbs.Status(dir); exists {
			state = filepanel.ThumbnailsOutdated
			if upToDate {
				state = filepanel.ThumbnailsUpToDate
			}
		}
		return thumbInfoMsg{BaseMessage: BaseMessage{reqID: reqID}, dir: dir, state: state}
	}
}

// refreshThumbInfo shows the cached state of the thumbnails in the panels and reads it again in the
// background when it is old
func (m *model) refreshThumbInfo() tea.Cmd {
	if m.thumbInfos == nil || len(m.thumbInfos) > maxGitInfoEntries {
		m.thumbInfos = make(map[string]thumbInfoEntry)
	}
	var cmds []tea.Cmd
	for i := range m.fileModel.FilePanels {
		p := &m.fileModel.FilePanels[i]
		if !gitUsable(p.Location) {
			p.Thumbnails = filepanel.ThumbnailsNone
			continue
		}
		e, known := m.thumbInfos[p.Location]
		p.Thumbnails = e.state
		if m.thumbsBusy[p.Location] > 0 {
			p.Thumbnails = filepanel.ThumbnailsGenerating
		}
		if e.loading || (known && time.Since(e.fetched) < thumbInfoRefresh) {
			continue
		}
		e.loading = true
		m.thumbInfos[p.Location] = e
		cmds = append(cmds, thumbInfoCmd(m.nextIoReqCnt(), p.Location))
	}
	return tea.Batch(cmds...)
}
