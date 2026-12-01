package processbar

import (
	"errors"
	"sync"
)

// ErrCancelled is returned by operations that stopped because the user cancelled them
var ErrCancelled = errors.New("stopped by user")

// cancelSet remembers the processes the user asked to cancel. It is shared with the
// goroutines that run the operations.
type cancelSet struct {
	mu        sync.Mutex
	requested map[string]struct{}
}

func (c *cancelSet) request(id string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.requested[id] = struct{}{}
}

func (c *cancelSet) isRequested(id string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	_, ok := c.requested[id]
	return ok
}

// IsCancelRequested tells if the user asked to stop the process. Operations check it between steps.
func (m *Model) IsCancelRequested(id string) bool {
	return m.cancels != nil && m.cancels.isRequested(id)
}

// CancelSelected asks the selected process to stop. It returns false if there is nothing to stop.
func (m *Model) CancelSelected() bool {
	p, ok := m.SelectedProcess()
	if !ok || p.State != InOperation || !p.Operation.Cancellable() || m.cancels == nil {
		return false
	}
	m.cancels.request(p.ID)
	return true
}

// SelectedProcess returns the process under the cursor
func (m *Model) SelectedProcess() (Process, bool) {
	processes := m.getSortedProcesses()
	if m.cursor < 0 || m.cursor >= len(processes) {
		return Process{}, false
	}
	return processes[m.cursor], true
}
