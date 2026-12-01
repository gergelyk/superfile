package internal

import (
	"context"
	"os/exec"
	"regexp"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/yorukot/superfile/src/internal/ui/notify"
)

const gioTimeout = 15 * time.Second

var trashAttrRe = regexp.MustCompile(
	`trash::orig-path=(.*?)(?: trash::deletion-date=(\S+))?$`)

type trashEntry struct {
	uri, path, date string
}

// listTrash returns the trashed items, the most recently deleted first
func listTrash() ([]trashEntry, error) {
	ctx, cancel := context.WithTimeout(context.Background(), gioTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "gio", "list", "-a", "trash::orig-path,trash::deletion-date",
		"trash:///").Output()
	if err != nil {
		return nil, err
	}
	var entries []trashEntry
	for line := range strings.SplitSeq(string(out), "\n") {
		fields := strings.Split(line, "\t")
		if len(fields) < 4 { //nolint:mnd // name, size, type, attributes
			continue
		}
		match := trashAttrRe.FindStringSubmatch(fields[3])
		if match == nil {
			continue
		}
		entries = append(entries, trashEntry{"trash:///" + fields[0], match[1], match[2]})
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].date > entries[j].date })
	return entries, nil
}

// openTrashPicker lists the trashed items by their original paths
func (m *model) openTrashPicker() {
	if _, err := exec.LookPath("gio"); err != nil {
		m.showNotify("gio not found", "Restoring from the trash needs the gio command", notify.NoAction)
		return
	}
	entries, err := listTrash()
	if err != nil {
		m.showNotify("Cannot list the trash", err.Error(), notify.NoAction)
		return
	}
	if len(entries) == 0 {
		m.showNotify("Trash is empty", "There is nothing to restore", notify.NoAction)
		return
	}
	paths := make([]string, len(entries))
	dates := make([]string, len(entries))
	m.pendingTrash = make([]string, len(entries))
	for i, e := range entries {
		paths[i], m.pendingTrash[i] = e.path, e.uri
		dates[i] = strings.Replace(e.date, "T", " ", 1)
	}
	m.pickerPurpose = pickTrash
	m.editorPicker.Open("Restore from trash", paths)
	m.editorPicker.SetColumns(make([]string, len(entries)), dates)
}

// restoreFromTrash puts the chosen item back to its original path
func (m *model) restoreFromTrash(idx int) tea.Cmd {
	if idx < 0 || idx >= len(m.pendingTrash) {
		return nil
	}
	uri := m.pendingTrash[idx]
	reqID := m.nextIoReqCnt()
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), gioTimeout)
		defer cancel()
		out, err := exec.CommandContext(ctx, "gio", "trash", "--restore", uri).CombinedOutput()
		if err != nil {
			return NewNotifyModalMsg(notify.New(true, "Cannot restore", strings.TrimSpace(string(out)),
				notify.NoAction), reqID)
		}
		return nil
	}
}
