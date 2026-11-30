package internal

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/yorukot/superfile/src/internal/remote"
	"github.com/yorukot/superfile/src/internal/ui/notify"
)

// VerifyDoneMsg reports the result of verifying a file
type VerifyDoneMsg struct {
	BaseMessage

	title string
	text  string
}

// ApplyToModel shows the result
func (msg VerifyDoneMsg) ApplyToModel(m *model) tea.Cmd {
	m.notifyModel = notify.New(true, msg.title, msg.text, notify.NoAction)
	return nil
}

// verifyFocused checks the GPG signature (.asc) or the checksums (.md5) under the cursor
func (m *model) verifyFocused() tea.Cmd {
	panel := m.getFocusedFilePanel()
	if panel.Empty() {
		return nil
	}
	path := panel.GetFocusedItem().Location
	if remote.IsPath(path) {
		m.showNotify("Cannot verify", "Only local files are supported", notify.NoAction)
		return nil
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".asc":
		return func() tea.Msg { return verifySignature(path) }
	case ".md5":
		return func() tea.Msg { return verifyChecksums(path) }
	}
	m.showNotify("Nothing to verify", "Select a .asc signature or a .md5 file", notify.NoAction)
	return nil
}

func verifySignature(sig string) tea.Msg {
	title := "Signature of " + filepath.Base(strings.TrimSuffix(sig, filepath.Ext(sig)))
	out, err := exec.Command("gpg", "--verify", sig).CombinedOutput()
	text := strings.TrimSpace(string(out))
	if err != nil {
		return VerifyDoneMsg{title: title + " is NOT valid", text: text + "\n" + err.Error()}
	}
	return VerifyDoneMsg{title: title + " is valid", text: text}
}

// parseMD5Line parses a line of the md5sum format: "<hash>  <name>" or "<hash> *<name>"
func parseMD5Line(line string) (string, string, bool) {
	sum, name, ok := strings.Cut(strings.TrimSpace(line), " ")
	if !ok || len(sum) != 32 {
		return "", "", false
	}
	name = strings.TrimPrefix(strings.TrimPrefix(name, " "), "*")
	return strings.ToLower(sum), name, name != ""
}

func verifyChecksums(sumFile string) tea.Msg {
	title := "Checksums in " + filepath.Base(sumFile)
	f, err := os.Open(sumFile)
	if err != nil {
		return VerifyDoneMsg{title: title, text: err.Error()}
	}
	defer f.Close()
	dir := filepath.Dir(sumFile)
	ok := 0
	var bad []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		sum, name, valid := parseMD5Line(sc.Text())
		if !valid {
			continue
		}
		got, err := fileMD5(filepath.Join(dir, filepath.FromSlash(name)))
		switch {
		case err != nil:
			bad = append(bad, name+": MISSING or unreadable")
		case got != sum:
			bad = append(bad, name+": FAILED")
		default:
			ok++
		}
	}
	if len(bad) == 0 {
		return VerifyDoneMsg{title: title + " match", text: fmt.Sprintf("%d file(s) OK", ok)}
	}
	return VerifyDoneMsg{
		title: title + " do NOT match",
		text:  fmt.Sprintf("%d OK, %d bad:\n%s", ok, len(bad), formatLimited(bad)),
	}
}
