package internal

import (
	"archive/tar"
	stdzip "archive/zip"
	"bytes"
	"compress/flate"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/yeka/zip"

	"github.com/yorukot/superfile/src/internal/ui/processbar"
)

type archiveFormat int

const (
	formatZip archiveFormat = iota
	formatTar
	formatTgz
	format7z
	archiveFormatCount
)

const (
	maxCompressLevel     = 9
	defaultZipLevel      = 6
	default7zLevel       = 5
	defaultCompressLevel = defaultZipLevel
	dirArchivePerm       = 0o755
	cancelPollInterval   = 100 * time.Millisecond
)

func (f archiveFormat) String() string {
	return [...]string{"zip", "tar", "tar.gz", "7z"}[f]
}

// suffix is the file name suffix of the format, with the dot
func (f archiveFormat) suffix() string {
	return "." + f.String()
}

// hasLevel tells if the format has a selectable compression level
func (f archiveFormat) hasLevel() bool { return f != formatTar }

// hasPassword tells if the format can be password protected
func (f archiveFormat) hasPassword() bool { return f == formatZip || f == format7z }

// compressOptions are the options of the archive that is created
type compressOptions struct {
	format   archiveFormat
	level    int // 0 (no compression) to 9
	password string
}

func defaultCompressOptions(f archiveFormat) compressOptions {
	o := compressOptions{format: f, level: defaultZipLevel}
	if f == format7z {
		o.level = default7zLevel
	}
	return o
}

// writeArchive writes the archive to the target path
func writeArchive(sources []string, target, topDir string, opts compressOptions,
	processBar *processbar.Model, p *processbar.Process) error {
	if opts.format == format7z {
		return write7z(sources, target, topDir, opts, func() bool { return processBar.IsCancelRequested(p.ID) })
	}
	f, err := os.Create(target)
	if err != nil {
		return err
	}
	var w archiveWriter
	switch opts.format {
	case formatZip:
		w = newZipArchiveWriter(f, opts)
	case formatTar:
		w = &tarArchiveWriter{tw: tar.NewWriter(f)}
	case formatTgz:
		gz, gzErr := gzip.NewWriterLevel(f, opts.level)
		if gzErr != nil {
			_ = f.Close()
			return gzErr
		}
		w = &tarArchiveWriter{tw: tar.NewWriter(gz), gz: gz}
	case format7z, archiveFormatCount:
	}
	err = walkSources(sources, topDir, processBar, p, w)
	if cerr := w.close(); err == nil {
		err = cerr
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

type archiveWriter interface {
	// add writes one entry. name uses slashes, and is without the trailing slash for directories.
	add(path, name string, info os.FileInfo) error
	close() error
}

// walkSources adds all the sources and what they contain to the writer
func walkSources(sources []string, topDir string, processBar *processbar.Model, p *processbar.Process,
	w archiveWriter) error {
	if topDir != "" {
		info, err := os.Stat(filepath.Dir(sources[0]))
		if err != nil {
			return err
		}
		if err = w.add("", topDir, dirInfo{info}); err != nil {
			return err
		}
	}
	for _, src := range sources {
		if err := walkSource(src, topDir, processBar, p, w); err != nil {
			return err
		}
	}
	return nil
}

// walkSource adds one source and what it contains to the writer
func walkSource(src, topDir string, processBar *processbar.Model, p *processbar.Process, w archiveWriter) error {
	parent := filepath.Dir(src)
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		p.CurrentFile = filepath.Base(path)
		if err != nil {
			return err
		}
		if processBar.IsCancelRequested(p.ID) {
			return processbar.ErrCancelled
		}
		rel, err := filepath.Rel(parent, path)
		if err != nil {
			return err
		}
		if topDir != "" {
			rel = filepath.Join(topDir, rel)
		}
		if err = w.add(path, filepath.ToSlash(rel), info); err != nil {
			return err
		}
		p.Done++
		processBar.TrySendingUpdateProcessMsg(*p)
		return nil
	})
}

// dirInfo presents any file info as a directory, for the top directory
type dirInfo struct{ os.FileInfo }

func (d dirInfo) IsDir() bool       { return true }
func (d dirInfo) Mode() os.FileMode { return os.ModeDir | dirArchivePerm }
func (d dirInfo) ModTime() time.Time {
	return time.Now()
}

// zipArchiveWriter writes zip files. The standard library has the selectable compression level,
// the encrypting fork has the passwords. Encrypted files are compressed with its default level.
type zipArchiveWriter struct {
	std      *stdzip.Writer
	enc      *zip.Writer
	password string
	store    bool
}

func newZipArchiveWriter(out io.Writer, opts compressOptions) *zipArchiveWriter {
	z := &zipArchiveWriter{password: opts.password, store: opts.level == 0}
	if opts.password != "" {
		z.enc = zip.NewWriter(out)
		return z
	}
	z.std = stdzip.NewWriter(out)
	z.std.RegisterCompressor(stdzip.Deflate, func(w io.Writer) (io.WriteCloser, error) {
		return flate.NewWriter(w, opts.level)
	})
	return z
}

func (z *zipArchiveWriter) add(path, name string, info os.FileInfo) error {
	var hw io.Writer
	var err error
	if z.enc != nil {
		hw, err = z.addEncrypted(name, info)
	} else {
		hw, err = z.addPlain(name, info)
	}
	if err != nil || info.IsDir() {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		target, linkErr := os.Readlink(path)
		if linkErr != nil {
			return linkErr
		}
		_, err = io.WriteString(hw, target)
		return err
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	_, err = io.Copy(hw, file)
	return err
}

func (z *zipArchiveWriter) addPlain(name string, info os.FileInfo) (io.Writer, error) {
	header, err := stdzip.FileInfoHeader(info)
	if err != nil {
		return nil, err
	}
	header.Name = name
	header.Method = stdzip.Deflate
	if z.store || info.IsDir() {
		header.Method = stdzip.Store
	}
	if info.IsDir() {
		header.Name += "/"
	}
	return z.std.CreateHeader(header)
}

func (z *zipArchiveWriter) addEncrypted(name string, info os.FileInfo) (io.Writer, error) {
	header, err := zip.FileInfoHeader(info)
	if err != nil {
		return nil, err
	}
	header.Name = name
	header.Method = zip.Deflate
	if z.store || info.IsDir() {
		header.Method = zip.Store
	}
	if info.IsDir() {
		header.Name += "/"
	} else {
		header.SetPassword(z.password)
		header.SetEncryptionMethod(zip.AES256Encryption)
	}
	return z.enc.CreateHeader(header)
}

func (z *zipArchiveWriter) close() error {
	if z.enc != nil {
		return z.enc.Close()
	}
	return z.std.Close()
}

type tarArchiveWriter struct {
	tw *tar.Writer
	gz *gzip.Writer
}

func (t *tarArchiveWriter) add(path, name string, info os.FileInfo) error {
	link := ""
	if info.Mode()&os.ModeSymlink != 0 {
		var err error
		if link, err = os.Readlink(path); err != nil {
			return err
		}
	}
	header, err := tar.FileInfoHeader(info, link)
	if err != nil {
		return err
	}
	header.Name = name
	if info.IsDir() {
		header.Name += "/"
	}
	if err = t.tw.WriteHeader(header); err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return nil
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	_, err = io.Copy(t.tw, file)
	return err
}

func (t *tarArchiveWriter) close() error {
	err := t.tw.Close()
	if t.gz != nil {
		if gerr := t.gz.Close(); err == nil {
			err = gerr
		}
	}
	return err
}

// ErrNo7z is returned if no 7z program is installed. There is no 7z writer in Go.
var ErrNo7z = errors.New(
	"creating 7z needs the 7z program (p7zip or 7-zip), but it was not found")

// find7z returns the path of a 7z program
func find7z() (string, error) {
	for _, n := range []string{"7z", "7zz", "7za"} {
		if p, err := exec.LookPath(n); err == nil {
			return p, nil
		}
	}
	return "", ErrNo7z
}

// write7z creates the archive with the 7z program. Symbolic links are followed, so a top directory
// can be made of a temporary directory with links to the sources.
func write7z(sources []string, target, topDir string, opts compressOptions, cancelled func() bool) error {
	bin, err := find7z()
	if err != nil {
		return err
	}
	dir := filepath.Dir(sources[0])
	names := make([]string, 0, len(sources))
	for _, s := range sources {
		names = append(names, filepath.Base(s))
	}
	if topDir != "" {
		stage, mkErr := os.MkdirTemp("", "spf-7z-")
		if mkErr != nil {
			return mkErr
		}
		defer os.RemoveAll(stage)
		if mkErr = os.Mkdir(filepath.Join(stage, topDir), dirArchivePerm); mkErr != nil {
			return mkErr
		}
		for _, s := range sources {
			if mkErr = os.Symlink(s, filepath.Join(stage, topDir, filepath.Base(s))); mkErr != nil {
				return mkErr
			}
		}
		dir, names = stage, []string{topDir}
	}
	args := []string{"a", "-t7z", "-bd", "-y", "-mx=" + strconv.Itoa(opts.level)}
	if opts.password != "" {
		args = append(args, "-p"+opts.password, "-mhe=on")
	}
	args = append(args, "--", target)
	args = append(args, names...)
	// p7zip stores links as links unless -l is given. 7-Zip 21 and newer follows them by default and
	// refuses the -l switch with a command line error (exit code 7).
	err = run7z(bin, dir, slices.Insert(slices.Clone(args), 1, "-l"), cancelled)
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitCode() == sevenZipUsageError {
		err = run7z(bin, dir, args, cancelled)
	}
	return err
}

// sevenZipUsageError is the exit code of 7z for a command line error
const sevenZipUsageError = 7

// run7z runs the 7z program with the arguments in dir
func run7z(bin, dir string, args []string, cancelled func() bool) error {
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Start(); err != nil {
		return err
	}
	defer killWhenCancelled(cmd, cancelled)()
	err := cmd.Wait()
	if cancelled() {
		return processbar.ErrCancelled
	}
	if err != nil {
		lines := strings.Split(strings.TrimSpace(out.String()), "\n")
		return fmt.Errorf("7z failed: %w: %s", err, lines[len(lines)-1])
	}
	return nil
}

// killWhenCancelled kills the command once cancelled returns true. The returned function stops watching.
func killWhenCancelled(cmd *exec.Cmd, cancelled func() bool) func() {
	finished := make(chan struct{})
	go func() {
		ticker := time.NewTicker(cancelPollInterval)
		defer ticker.Stop()
		for {
			select {
			case <-finished:
				return
			case <-ticker.C:
				if cancelled() {
					_ = cmd.Process.Kill()
					return
				}
			}
		}
	}()
	return func() { close(finished) }
}
