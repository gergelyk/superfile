package internal

import (
	"archive/tar"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/yorukot/superfile/src/internal/ui/notify"
)

// backupSuffixRe matches the suffix .b01, .b02, ... of a backup
var backupSuffixRe = regexp.MustCompile(`\.b\d{2,}$`)

const (
	maxBackups       = 9999
	backupTmpPattern = ".%s.spf-restore"
)

// pendingRestore is a restore that waits for the confirmation to replace the existing item
type pendingRestore struct {
	backup string
	target string
}

// backupOrRestore backs up the item under the cursor, or restores it if it is a backup
func (m *model) backupOrRestore() tea.Cmd {
	panel := m.getFocusedFilePanel()
	if panel.Empty() {
		return nil
	}
	if m.rejectRemote("Cannot back up") {
		return nil
	}
	item := panel.GetFocusedItem().Location
	if !backupSuffixRe.MatchString(item) {
		return backupCmd(item)
	}
	target := backupSuffixRe.ReplaceAllString(item, "")
	if _, err := os.Lstat(target); err == nil {
		m.pendingRestoreItem = &pendingRestore{backup: item, target: target}
		m.notifyModel = notify.New(true, "Restore backup",
			"Replace "+target+" with the backup?", notify.RestoreBackupAction)
		return nil
	}
	return restoreCmd(item, target)
}

func (m *model) confirmRestore() tea.Cmd {
	r := m.pendingRestoreItem
	m.pendingRestoreItem = nil
	if r == nil {
		return nil
	}
	return restoreCmd(r.backup, r.target)
}

// backupResultMsg reports the result of a backup or a restore
type backupResultMsg struct {
	BaseMessage

	// title and err describe a failure, done tells what was done otherwise
	title string
	done  string
	err   error
}

func (msg backupResultMsg) ApplyToModel(m *model) tea.Cmd {
	m.fileModel.UpdateFilePanelsIfNeeded(true)
	if msg.err != nil {
		m.showNotify(msg.title, msg.err.Error(), notify.NoAction)
		return nil
	}
	m.showNotify(msg.title, msg.done, notify.NoAction)
	return nil
}

func backupCmd(item string) tea.Cmd {
	return func() tea.Msg {
		target, err := makeBackup(item)
		if err != nil {
			return backupResultMsg{title: "Backup failed", err: err}
		}
		return backupResultMsg{title: "Backup created", done: target}
	}
}

func restoreCmd(backup, target string) tea.Cmd {
	return func() tea.Msg {
		if err := restoreBackup(backup, target); err != nil {
			return backupResultMsg{title: "Restore failed", err: err}
		}
		return backupResultMsg{title: "Backup restored", done: target}
	}
}

// nextBackupPath returns the name item.bNN, where NN is one more than the biggest number in use
func nextBackupPath(item string) (string, error) {
	entries, err := os.ReadDir(filepath.Dir(item))
	if err != nil {
		return "", err
	}
	prefix := filepath.Base(item) + ".b"
	highest := 0
	for _, e := range entries {
		digits, ok := strings.CutPrefix(e.Name(), prefix)
		if !ok || digits == "" || strings.Trim(digits, "0123456789") != "" {
			continue
		}
		if n, convErr := strconv.Atoi(digits); convErr == nil {
			highest = max(highest, n)
		}
	}
	if highest >= maxBackups {
		return "", errors.New("too many backups")
	}
	return fmt.Sprintf("%s.b%02d", item, highest+1), nil
}

// makeBackup copies a file, or archives a directory in a tar file, to the next free backup name
func makeBackup(item string) (string, error) {
	info, err := os.Lstat(item)
	if err != nil {
		return "", err
	}
	target, err := nextBackupPath(item)
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		err = writeDirTar(item, target)
	} else {
		err = copyEntry(item, target, info)
	}
	if err != nil {
		_ = os.Remove(target)
		return "", err
	}
	return target, nil
}

// copyEntry copies a regular file or recreates a symbolic link
func copyEntry(src, dst string, info os.FileInfo) error {
	if info.Mode()&os.ModeSymlink != 0 {
		link, err := os.Readlink(src)
		if err != nil {
			return err
		}
		return os.Symlink(link, dst)
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err = io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

// writeDirTar archives the directory, its entries are named after the directory
func writeDirTar(dir, target string) error {
	f, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	w := &tarArchiveWriter{tw: tar.NewWriter(f)}
	base := filepath.Base(dir)
	err = filepath.Walk(dir, func(p string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, relErr := filepath.Rel(dir, p)
		if relErr != nil {
			return relErr
		}
		return w.add(p, path.Join(base, filepath.ToSlash(rel)), info)
	})
	if cerr := w.close(); err == nil {
		err = cerr
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// isDirBackup tells whether the file is a tar archive of a directory called base
func isDirBackup(backup, base string) bool {
	f, err := os.Open(backup)
	if err != nil {
		return false
	}
	defer f.Close()
	h, err := tar.NewReader(f).Next()
	return err == nil && h.Typeflag == tar.TypeDir && strings.TrimSuffix(h.Name, "/") == base
}

// restoreBackup replaces target with the backup. The data is first restored next to the target,
// so a failure leaves the existing item untouched.
func restoreBackup(backup, target string) error {
	tmp := filepath.Join(filepath.Dir(target), fmt.Sprintf(backupTmpPattern, filepath.Base(target)))
	if err := os.RemoveAll(tmp); err != nil {
		return err
	}
	info, err := os.Lstat(backup)
	if err != nil {
		return err
	}
	if info.Mode().IsRegular() && isDirBackup(backup, filepath.Base(target)) {
		err = extractDirTar(backup, tmp)
	} else {
		err = copyEntry(backup, tmp, info)
	}
	if err != nil {
		_ = os.RemoveAll(tmp)
		return err
	}
	if err = os.RemoveAll(target); err != nil {
		_ = os.RemoveAll(tmp)
		return err
	}
	return os.Rename(tmp, target)
}

// extractDirTar extracts a tar made by writeDirTar to dest, the first path element is dropped
func extractDirTar(backup, dest string) error {
	f, err := os.Open(backup)
	if err != nil {
		return err
	}
	defer f.Close()
	tr := tar.NewReader(f)
	for {
		h, nextErr := tr.Next()
		if errors.Is(nextErr, io.EOF) {
			return nil
		}
		if nextErr != nil {
			return nextErr
		}
		_, rel, _ := strings.Cut(path.Clean(h.Name), "/")
		if !filepath.IsLocal(filepath.FromSlash(rel)) && rel != "" {
			return fmt.Errorf("unsafe path in the backup: %s", h.Name)
		}
		if err = extractTarEntry(tr, h, filepath.Join(dest, filepath.FromSlash(rel))); err != nil {
			return err
		}
	}
}

func extractTarEntry(tr *tar.Reader, h *tar.Header, p string) error {
	const dirPerm = 0o700
	switch h.Typeflag {
	case tar.TypeDir:
		return os.MkdirAll(p, h.FileInfo().Mode().Perm()|dirPerm)
	case tar.TypeSymlink:
		return os.Symlink(h.Linkname, p)
	case tar.TypeReg:
		out, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, h.FileInfo().Mode().Perm())
		if err != nil {
			return err
		}
		if _, err = io.Copy(out, tr); err != nil {
			_ = out.Close()
			return err
		}
		return out.Close()
	}
	return nil
}
