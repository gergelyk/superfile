package internal

import (
	"crypto/md5" //nolint:gosec // checksum files are for integrity checks, not security
	"encoding/hex"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/yorukot/superfile/src/internal/common"
	"github.com/yorukot/superfile/src/internal/remote"
	"github.com/yorukot/superfile/src/internal/ui/notify"
	"github.com/yorukot/superfile/src/pkg/thumbs"
)

// pickerPurpose tells what the item picker dialog is used for
type pickerPurpose int

const (
	pickEditor pickerPurpose = iota
	pickProperty
	pickProduct
	pickContainer
	pickBranch
	pickStage
	pickLog
	pickTrash
	pickExif
)

// Indexes of the products in the picker
const (
	productMD5 = iota
	productSignature
)

const productFilePerm = 0o644

var productNames = []string{ //nolint:gochecknoglobals // const
	"MD5 checksum file for all (.md5)",
	"Detached GPG signature (.asc)",
}

// openProductPicker asks which product to generate for the selected files
func (m *model) openProductPicker() {
	if m.getFocusedFilePanel().Empty() {
		return
	}
	m.pickerPurpose = pickProduct
	m.editorPicker.Open("Generate", productNames)
}

// productTargets returns the selected files, or the focused item if nothing is selected
func (m *model) productTargets() []string {
	panel := m.getFocusedFilePanel()
	files := panel.GetSelectedLocationsSortedAsVisible()
	if len(files) == 0 && !panel.Empty() {
		files = []string{panel.GetFocusedItem().Location}
	}
	return files
}

func (m *model) generateProduct(idx int) tea.Cmd {
	files := m.productTargets()
	var local []string
	for _, f := range files {
		if remote.IsPath(f) {
			m.showNotify("Cannot generate", "Only local files are supported", notify.NoAction)
			return nil
		}
		if info, err := os.Stat(f); err == nil && info.Mode().IsRegular() {
			local = append(local, f)
		}
	}
	if len(local) == 0 {
		m.showNotify("Nothing to generate", "No suitable files are selected", notify.NoAction)
		return nil
	}
	if idx == productMD5 {
		m.openMD5NameModal(local)
		return nil
	}
	return gpgStep(local, 0, nil)
}

// generateThumbnails makes the .thumbs of the selected images, or of the image under the cursor
func (m *model) generateThumbnails() tea.Cmd {
	var images []string
	panel := m.getFocusedFilePanel()
	targets := panel.GetSelectedLocationsSortedAsVisible()
	// Without a selection, all the images of the directory get thumbnails
	if len(targets) == 0 {
		for i := range panel.ElemCount() {
			targets = append(targets, panel.GetElementAtIdx(i).Location)
		}
	}
	for _, f := range targets {
		if remote.IsPath(f) {
			m.showNotify("Cannot generate", "Only local files are supported", notify.NoAction)
			return nil
		}
		if thumbs.Supported(f) {
			images = append(images, f)
		}
	}
	if len(images) == 0 {
		m.showNotify("Nothing to generate", "No images (jpg, png, gif) were found", notify.NoAction)
		return nil
	}
	if m.thumbsBusy == nil {
		m.thumbsBusy = map[string]int{}
	}
	// One count per directory, makeThumbs reports each directory once
	dirs := map[string]bool{}
	for _, f := range images {
		dirs[filepath.Dir(f)] = true
	}
	for d := range dirs {
		m.thumbsBusy[d]++
	}
	return func() tea.Msg { return makeThumbs(images) }
}

// ProductsDoneMsg reports the result of generating files
type ProductsDoneMsg struct {
	BaseMessage

	title string
	text  string
	// thumbDirs are the directories whose thumbnails were generated
	thumbDirs []string
}

// ApplyToModel shows the result
func (msg ProductsDoneMsg) ApplyToModel(m *model) tea.Cmd {
	for _, d := range msg.thumbDirs {
		if m.thumbsBusy[d] <= 1 {
			delete(m.thumbsBusy, d)
		} else {
			m.thumbsBusy[d]--
		}
	}
	m.fileModel.UpdateFilePanelsIfNeeded(true)
	m.invalidateGitInfo()
	m.notifyModel = notify.New(true, msg.title, msg.text, notify.NoAction)
	return nil
}

func generateDone(what string, files []string, errs []error) tea.Msg {
	failed := len(errs)
	if failed == 0 {
		return ProductsDoneMsg{title: what + " generated", text: fmt.Sprintf("%d file(s) done", len(files))}
	}
	lines := make([]string, 0, failed)
	for _, e := range errs {
		lines = append(lines, e.Error())
	}
	return ProductsDoneMsg{
		title: what + " generated with errors",
		text:  fmt.Sprintf("%d of %d failed:\n%s", failed, len(files), formatLimited(lines)),
	}
}

// md5FileName is the default name of the cumulative checksum file created next to the files
const md5FileName = "checksums.md5"

// openMD5NameModal asks for the name of the checksum file of the files
func (m *model) openMD5NameModal(files []string) {
	m.typingModal.location = filepath.Dir(files[0])
	m.typingModal.pinLocation = ""
	m.typingModal.md5Sources = files
	m.typingModal.open = true
	m.typingModal.err = ""
	m.typingModal.textInput = common.GenerateNewFileTextInput()
	m.typingModal.textInput.Placeholder = "name of the checksum file"
	m.typingModal.textInput.SetValue(md5FileName)
	m.typingModal.nameSelectEnd = len([]rune(strings.TrimSuffix(md5FileName, filepath.Ext(md5FileName))))
	m.typingModal.nameSelected = true
	m.typingModal.textInput.SetCursor(m.typingModal.nameSelectEnd)
	m.firstTextInput = true
}

// confirmMD5Name writes the checksum file with the typed name
func (m *model) confirmMD5Name() tea.Cmd {
	name := strings.TrimSpace(m.typingModal.textInput.Value())
	files := m.typingModal.md5Sources
	dir := m.typingModal.location
	switch {
	case name == "" || name != filepath.Base(name) || name == "." || name == "..":
		m.typingModal.err = "Invalid file name"
		return nil
	case slices.Contains(files, filepath.Join(dir, name)):
		m.typingModal.err = "The file is one of the checksummed files"
		return nil
	}
	if _, err := os.Lstat(filepath.Join(dir, name)); err == nil {
		m.typingModal.err = "A file with this name already exists"
		return nil
	}
	m.cancelTypingModal()
	return func() tea.Msg { return generateDone("Checksum file", files, writeMD5s(files, name)) }
}

// fileMD5 returns the hex md5 checksum of a file
func fileMD5(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := md5.New() //nolint:gosec // see import
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

// writeMD5s writes the checksums of all files to one checksums.md5 file in the md5sum format.
// The file is created in the directory of the first file, names are relative to it.
func writeMD5s(files []string, name string) []error {
	dir := filepath.Dir(files[0])
	var errs []error
	var sb strings.Builder
	for _, f := range files {
		rel, err := filepath.Rel(dir, f)
		if err != nil || strings.HasPrefix(rel, "..") {
			errs = append(errs, fmt.Errorf("%s: not in %s", filepath.Base(f), dir))
			continue
		}
		sum, err := fileMD5(f)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", rel, err))
			continue
		}
		sb.WriteString(sum + "  " + filepath.ToSlash(rel) + "\n")
	}
	if sb.Len() == 0 {
		return errs
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(sb.String()), productFilePerm); err != nil {
		errs = append(errs, err)
	}
	return errs
}

// makeThumbs makes the thumbnails of new and changed images, and removes the outdated ones
func makeThumbs(files []string) tea.Msg {
	var errs []error
	made, upToDate := 0, 0
	dirs := map[string]bool{}
	for _, f := range files {
		dirs[filepath.Dir(f)] = true
		generated, err := thumbs.Generate(f)
		switch {
		case err != nil:
			errs = append(errs, fmt.Errorf("%s: %w", filepath.Base(f), err))
		case generated:
			made++
		default:
			upToDate++
		}
	}
	removed := 0
	for dir := range dirs {
		removed += thumbs.Clean(dir)
	}
	text := fmt.Sprintf("%d made, %d up to date, %d outdated removed", made, upToDate, removed)
	thumbDirs := slices.Collect(maps.Keys(dirs))
	if len(errs) == 0 {
		return ProductsDoneMsg{title: "Thumbnails generated", text: text, thumbDirs: thumbDirs}
	}
	lines := make([]string, 0, len(errs))
	for _, e := range errs {
		lines = append(lines, e.Error())
	}
	return ProductsDoneMsg{
		title: "Thumbnails generated with errors",
		text:  fmt.Sprintf("%s\n%d failed:\n%s", text, len(errs), formatLimited(lines)),

		thumbDirs: thumbDirs,
	}
}

// gpgStepMsg is sent after gpg signed one file
type gpgStepMsg struct {
	BaseMessage

	files []string
	next  int
	errs  []error
}

// ApplyToModel goes on with the next file
func (msg gpgStepMsg) ApplyToModel(_ *model) tea.Cmd {
	return gpgStep(msg.files, msg.next, msg.errs)
}

// gpgStep signs files[i] with the default key. gpg gets the terminal, so that it can ask for a passphrase.
func gpgStep(files []string, i int, errs []error) tea.Cmd {
	if i >= len(files) {
		return func() tea.Msg { return generateDone("Signatures", files, errs) }
	}
	file := files[i]
	//nolint:gosec // the files are the ones chosen by the user
	cmd := exec.Command("gpg", "--yes", "--armor", "--detach-sign", "--output", file+".asc", "--", file)
	return tea.ExecProcess(cmd, func(err error) tea.Msg {
		next := errs
		if err != nil {
			next = append(slices.Clone(errs), fmt.Errorf("%s: %s", filepath.Base(file), strings.TrimSpace(err.Error())))
		}
		return gpgStepMsg{files: files, next: i + 1, errs: next}
	})
}
