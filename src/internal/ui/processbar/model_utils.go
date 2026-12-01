package processbar

import (
	"sort"

	"github.com/lithammer/shortuuid"
)

func (m *Model) cntProcesses() int {
	return len(m.processes)
}

func (m *Model) isValid() bool {
	return m.renderIndex <= m.cursor &&
		m.cursor <= m.renderIndex+cntRenderableProcess(m.height-borderSize)-1
}

func (m *Model) viewHeight() int {
	return m.height - borderSize
}

func (m *Model) viewWidth() int {
	return m.width - borderSize
}

func (m *Model) GetHeight() int {
	return m.height
}

func (m *Model) GetWidth() int {
	return m.width
}

func (m *Model) getSortedProcesses() []Process {
	// save the processes in an array and sort them by start time
	// TODO : This is very inefficient and can be improved.
	// The whole design needs to be changed so that we dont need to recreate the slice
	// and sort on each render. Idea : Maintain two slices - completed, ongoing
	// Processes should be added / removed to the slice on correct time, and we dont
	// need to redo slice formation and sorting on each render.
	// TODO : One idea is that we can use google/btree to store processes
	// have process implement a Less() method, and we can do O(logn) inserts/deletes
	// To make sure its always stored in an order we want. And then iterate in O(n)
	// in render()
	processes := m.GetProcessesSlice()
	// the newest process goes first
	sort.Slice(processes, func(i, j int) bool {
		if !processes[i].StartTime.Equal(processes[j].StartTime) {
			return processes[i].StartTime.After(processes[j].StartTime)
		}
		return processes[i].ID < processes[j].ID
	})

	return processes
}

func (m *Model) newReqCnt() int {
	m.reqCnt++
	return m.reqCnt
}

// TODO: Maybe make sure that there isn't any existing process with this UUID
func (m *Model) newUUIDForProcess() string {
	return shortuuid.New()
}

// Copy of the current processes for read only purpose
func (m *Model) GetProcessesSlice() []Process {
	var processes []Process
	for _, p := range m.processes {
		processes = append(processes, p)
	}
	return processes
}
