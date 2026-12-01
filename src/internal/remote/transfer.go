package remote

import (
	"crypto/sha1" //nolint:gosec // only used to name temp directories
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"sync"
)

const (
	tmpDirPerm = 0o700
	permMask   = 0o777
	hashLen    = 6
)

// The functions below work on both local and remote paths

func statAny(p string, nofollow bool) (os.FileInfo, error) {
	switch {
	case IsPath(p) && nofollow:
		return Lstat(p)
	case IsPath(p):
		return Stat(p)
	case nofollow:
		return os.Lstat(p)
	}
	return os.Stat(p)
}

func readDirAny(p string) ([]os.DirEntry, error) {
	if IsPath(p) {
		return ReadDir(p)
	}
	return os.ReadDir(p)
}

func mkdirAny(p string, mode os.FileMode) error {
	if IsPath(p) {
		return MkdirAll(p)
	}
	return os.MkdirAll(p, mode)
}

func openAny(p string) (io.ReadCloser, error) {
	if !IsPath(p) {
		return os.Open(p)
	}
	h, rel, err := resolve(p)
	if err != nil {
		return nil, err
	}
	c, err := client(h)
	if err != nil {
		return nil, err
	}
	f, err := c.Open(rel)
	return f, wrapErr(h, err)
}

func createAny(p string, mode os.FileMode) (io.WriteCloser, error) {
	if !IsPath(p) {
		return os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode)
	}
	h, rel, err := resolve(p)
	if err != nil {
		return nil, err
	}
	c, err := client(h)
	if err != nil {
		return nil, err
	}
	f, err := c.Create(rel)
	if err != nil {
		return nil, wrapErr(h, err)
	}
	// Permissions are best effort, some servers do not allow changing them
	_ = c.Chmod(rel, mode)
	return f, nil
}

// RemoveAny deletes a local or remote path and everything inside it
func RemoveAny(p string) error {
	if IsPath(p) {
		return RemoveAll(p)
	}
	return os.RemoveAll(p)
}

// Copy copies the file or directory src to dst. Each of them can be local or remote.
// onFile is called after every copied file.
// cancelled is polled between files and while copying data, and can be nil. When it returns true the copy
// stops with ErrCancelled and the incomplete destination file is removed.
func Copy(src, dst string, onFile func(name string), cancelled func() bool) error {
	defer invalidate()
	return copyTree(src, dst, onFile, cancelled)
}

// ErrCancelled is returned when the cancelled function reports true
var ErrCancelled = errors.New("operation cancelled")

func copyTree(src, dst string, onFile func(name string), cancelled func() bool) error {
	if cancelled != nil && cancelled() {
		return ErrCancelled
	}
	info, err := statAny(src, true)
	if err != nil {
		return fmt.Errorf("failed to stat source: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		// Links are followed, but not the ones to directories, as they could form loops
		if info, err = statAny(src, false); err != nil || info.IsDir() {
			slog.Warn("Skipping symlink while copying", "path", src, "error", err)
			return nil
		}
	}
	if info.IsDir() {
		if err = mkdirAny(dst, info.Mode().Perm()); err != nil {
			return fmt.Errorf("failed to create destination directory: %w", err)
		}
		entries, err := readDirAny(src) //nolint:govet // intentional err shadow
		if err != nil {
			return fmt.Errorf("failed to read source directory: %w", err)
		}
		for _, entry := range entries {
			name := entry.Name()
			if err = copyTree(joinAny(src, name), joinAny(dst, name), onFile, cancelled); err != nil {
				return err
			}
		}
		return nil
	}
	if err = copyFile(src, dst, info.Mode().Perm(), cancelled); err != nil {
		return err
	}
	if onFile != nil {
		onFile(filepath.Base(src))
	}
	return nil
}

func joinAny(dir, name string) string {
	return filepath.Join(dir, name)
}

// cancelReader fails the read once cancelled reports true
type cancelReader struct {
	io.Reader

	cancelled func() bool
}

func (c cancelReader) Read(b []byte) (int, error) {
	if c.cancelled() {
		return 0, ErrCancelled
	}
	return c.Reader.Read(b)
}

func copyFile(src, dst string, mode os.FileMode, cancelled func() bool) error {
	in, err := openAny(src)
	if err != nil {
		return fmt.Errorf("failed to open source file: %w", err)
	}
	defer in.Close()
	out, err := createAny(dst, mode)
	if err != nil {
		return fmt.Errorf("failed to create destination file: %w", err)
	}
	var reader io.Reader = in
	if cancelled != nil {
		reader = cancelReader{Reader: in, cancelled: cancelled}
	}
	if _, err = io.Copy(out, reader); err != nil {
		_ = out.Close()
		if errors.Is(err, ErrCancelled) {
			_ = RemoveAny(dst)
			return ErrCancelled
		}
		return fmt.Errorf("failed to copy file contents: %w", err)
	}
	if err = out.Close(); err != nil {
		return fmt.Errorf("failed to finish destination file: %w", err)
	}
	return nil
}

// Move moves src to dst. Each of them can be local or remote.
func Move(src, dst string, onFile func(name string), cancelled func() bool) error {
	srcHost, _, srcRemote := Split(src)
	dstHost, _, dstRemote := Split(dst)
	if srcRemote && dstRemote && srcHost == dstHost {
		if err := Rename(src, dst); err == nil {
			return nil
		}
		// Renaming can fail on special cases, fall back to copying
	}
	if err := Copy(src, dst, onFile, cancelled); err != nil {
		return err
	}
	if err := RemoveAny(src); err != nil {
		return fmt.Errorf("failed to remove source after copy: %w", err)
	}
	return nil
}

// CountFiles returns how many files are in the local or remote path, recursively
func CountFiles(p string) (int, error) {
	info, err := statAny(p, true)
	if err != nil {
		return 0, err
	}
	if !info.IsDir() {
		return 1, nil
	}
	entries, err := readDirAny(p)
	if err != nil {
		return 0, err
	}
	total := 0
	for _, entry := range entries {
		n, err := CountFiles(joinAny(p, entry.Name()))
		if err != nil {
			return 0, err
		}
		total += n
	}
	return total, nil
}

type download struct {
	remote string
	size   int64
	mod    int64
}

var (
	downloadsMu sync.Mutex              //nolint:gochecknoglobals // shared app state
	downloads   = map[string]download{} //nolint:gochecknoglobals // shared app state
)

func tempRoot() string {
	return filepath.Join(os.TempDir(), fmt.Sprintf("spf-remote-%d", os.Getuid()))
}

// Materialize downloads a remote file to a temporary local file and returns its path.
// A local path is returned as it is.
func Materialize(p string) (string, error) {
	if !IsPath(p) {
		return p, nil
	}
	sum := sha1.Sum([]byte(p)) //nolint:gosec // not security related
	dir := filepath.Join(tempRoot(), hex.EncodeToString(sum[:hashLen]))
	if err := os.MkdirAll(dir, tmpDirPerm); err != nil {
		return "", err
	}
	_, rel, _ := Split(p)
	local := filepath.Join(dir, path.Base(rel))
	if err := Copy(p, local, nil, nil); err != nil {
		return "", err
	}
	info, err := os.Stat(local)
	if err != nil {
		return "", err
	}
	downloadsMu.Lock()
	downloads[local] = download{remote: p, size: info.Size(), mod: info.ModTime().UnixNano()}
	downloadsMu.Unlock()
	return local, nil
}

// PushIfChanged uploads a file returned by Materialize back to the server, if it was
// modified since. It tells whether something was uploaded.
func PushIfChanged(local string) (bool, error) {
	downloadsMu.Lock()
	d, ok := downloads[local]
	downloadsMu.Unlock()
	if !ok {
		return false, nil
	}
	info, err := os.Stat(local)
	if err != nil {
		return false, err
	}
	if info.Size() == d.size && info.ModTime().UnixNano() == d.mod {
		return false, nil
	}
	if err = Copy(local, d.remote, nil, nil); err != nil {
		return false, err
	}
	downloadsMu.Lock()
	downloads[local] = download{remote: d.remote, size: info.Size(), mod: info.ModTime().UnixNano()}
	downloadsMu.Unlock()
	return true, nil
}

// CleanUp closes all connections and removes the downloaded temporary files
func CleanUp() {
	CloseAll()
	downloadsMu.Lock()
	clear(downloads)
	downloadsMu.Unlock()
	_ = os.RemoveAll(tempRoot())
}
