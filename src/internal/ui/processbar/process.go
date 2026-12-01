package processbar

import (
	"fmt"
	"strings"
	"time"

	"github.com/yorukot/superfile/src/internal/remote"

	tea "charm.land/bubbletea/v2"

	"github.com/yorukot/superfile/src/config/icon"
	"github.com/yorukot/superfile/src/internal/common"
)

// Model for an individual process
// Note : Its size is ~ 800 bytes
type Process struct {
	ID          string
	CurrentFile string
	// TODO : We always want ErrorMsg to be set when State is
	// moved to Cancelled or Failed. To ensure it, we need to only allow state
	// change via helper functions and ask for the  errorMsg
	ErrorMsg  string
	Operation OperationType
	State     ProcessState
	Total     int
	Done      int
	DoneTime  time.Time
	StartTime time.Time
	// Full paths shown in the details. Dest is empty for operations without a destination.
	Sources []string
	Dest    string
}

type FileListProcessor func(items []string) (Process, []string)
type ProcessFinalizer func(state ProcessState, reqID int) tea.Msg
type ProcessRunner func(processor FileListProcessor, finalizer ProcessFinalizer, items []string, reqID int) tea.Msg

func NewProcess(id string, currentFile string, operation OperationType, total int) Process {
	return Process{
		ID:          id,
		CurrentFile: currentFile,
		Operation:   operation,
		State:       InOperation,
		Total:       total,
		Done:        0,
		StartTime:   time.Now(),
	}
}

type ProcessState int

const (
	InOperation ProcessState = iota
	Successful
	Cancelled
	Failed
)

// TODO : Should we store in a global map for efficiency ? At least need to prerender
// Yes, this is a Render() call, which is expensive
func (p ProcessState) Icon() string {
	switch p {
	case Failed:
		return common.ProcessErrorStyle.Render(icon.Warn)
	case Successful:
		return common.ProcessSuccessfulStyle.Bold(true).Render(icon.Done)
	case InOperation:
		return common.ProcessInOperationStyle.Render(icon.InOperation)
	case Cancelled:
		fallthrough
	default:
		return common.ProcessCancelStyle.Render(icon.Error)
	}
}

// GetDisplayName returns the one line description of the process: "HH:MM:SS <icon> <action>: <item>"
func (p *Process) GetDisplayName() string {
	return p.StartTime.Format(time.TimeOnly) + " " + p.Operation.GetIcon() + icon.Space + p.displayNameWithoutIcon()
}

// Percent returns how much of the process is done, 0-100
func (p *Process) Percent() int {
	if p.State == Successful {
		return percentMax
	}
	if p.Total <= 0 {
		return 0
	}
	return min(percentMax, p.Done*percentMax/p.Total)
}

const percentMax = 100

func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func (p *Process) displayNameWithoutIcon() string {
	switch p.State {
	case Cancelled:
		return p.Operation.GetName() + " cancelled: " + oneLine(p.ErrorMsg)
	case Failed:
		return p.Operation.GetName() + " failed: " + oneLine(p.ErrorMsg)
	case InOperation:
		return p.Operation.GetVerb() + ": " + p.CurrentFile
	case Successful:
	}
	if p.Total > 1 {
		return fmt.Sprintf("%s: %d files", p.Operation.GetPastVerb(), p.Total)
	}
	return p.Operation.GetPastVerb() + ": " + p.CurrentFile
}

func (s ProcessState) String() string {
	switch s {
	case InOperation:
		return "Running"
	case Successful:
		return "Done"
	case Failed:
		return "Failed"
	case Cancelled:
		return "Cancelled"
	}
	return ""
}

// Details describes the process with full paths, for the details dialog
func (p *Process) Details() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Operation: %s\n", p.Operation.GetName())
	fmt.Fprintf(&b, "State: %s\n", p.State)
	fmt.Fprintf(&b, "Started: %s\n", p.StartTime.Format(time.DateTime))
	if !p.DoneTime.IsZero() {
		fmt.Fprintf(&b, "Finished: %s (%s)\n", p.DoneTime.Format(time.DateTime),
			p.DoneTime.Sub(p.StartTime).Round(time.Millisecond))
	}
	fmt.Fprintf(&b, "Files: %d of %d\n", p.Done, p.Total)
	if len(p.Sources) > 0 {
		b.WriteString("\nFrom:\n")
		for i, s := range p.Sources {
			if i == maxDetailSources {
				fmt.Fprintf(&b, "... and %d more\n", len(p.Sources)-i)
				break
			}
			b.WriteString(remote.Label(s) + "\n")
		}
	}
	if p.Dest != "" {
		b.WriteString("\nTo:\n" + remote.Label(p.Dest) + "\n")
	}
	if p.ErrorMsg != "" {
		b.WriteString("\nMessage:\n" + p.ErrorMsg + "\n")
	}
	return b.String()
}
