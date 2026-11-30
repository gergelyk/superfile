package remote

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"strconv"
	"strings"
	"time"
)

// SchemeDocker is the scheme of the hosts that are containers of the local Docker. The Addr of such
// a host is the name of the container, it has no user and no port.
const (
	SchemeDocker  = "docker"
	segmentDocker = "docker:"

	dockerTimeout   = 30 * time.Second
	dockerFilePerm  = 0o644
	dockerLsMinCols = 9
	dockerDirOctal  = 8
	lsTypeCol       = 10
)

// ContainerHost returns the host of the container with the name
func ContainerHost(name string) Host { return Host{Scheme: SchemeDocker, Addr: name} }

// Container is a running Docker container
type Container struct {
	Name string
	ID   string
}

// RunningContainers lists the running containers
func RunningContainers() ([]Container, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dockerTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "docker", "ps", "--format", "{{.Names}}\t{{.ID}}").Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && len(exitErr.Stderr) > 0 {
			return nil, errors.New(strings.TrimSpace(string(exitErr.Stderr)))
		}
		return nil, err
	}
	var res []Container
	for line := range strings.SplitSeq(strings.TrimSpace(string(out)), "\n") {
		name, id, _ := strings.Cut(line, "\t")
		if name != "" {
			res = append(res, Container{Name: name, ID: id})
		}
	}
	return res, nil
}

// ConnectDocker makes the files of the running container available
func ConnectDocker(h Host) error {
	if Connected(h) {
		return nil
	}
	b := &dockerBackend{name: h.Addr}
	out, err := b.run(nil, "inspect", "-f", "{{.State.Running}}", h.Addr)
	if err != nil {
		return err
	}
	if strings.TrimSpace(string(out)) != "true" {
		return fmt.Errorf("%w: container %s is not running", ErrNotConnected, h.Addr)
	}
	mu.Lock()
	sessions[h] = &session{be: b}
	mu.Unlock()
	invalidate()
	return nil
}

// dockerBackend works with the docker command line. Listings need ls in the container, the rest
// uses mkdir, rm, mv and chmod. Reading and writing files uses docker cp, which needs nothing.
type dockerBackend struct {
	name string
}

func (b *dockerBackend) run(stdin io.Reader, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dockerTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "docker", args...)
	cmd.Stdin = stdin
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return out, dockerErr(err, stderr.String())
	}
	return out, nil
}

// dockerErr makes the failures of docker behave like the errors of the os package
func dockerErr(err error, stderr string) error {
	msg := strings.TrimSpace(stderr)
	if msg == "" {
		return err
	}
	switch {
	case strings.Contains(msg, "No such container"), strings.Contains(msg, "is not running"),
		strings.Contains(msg, "Cannot connect to the Docker daemon"):
		return fmt.Errorf("%w: %s", ErrNotConnected, msg)
	case strings.Contains(msg, "No such file or directory"), strings.Contains(msg, "Could not find the file"):
		return fmt.Errorf("%w: %s", fs.ErrNotExist, msg)
	case strings.Contains(msg, "Permission denied"):
		return fmt.Errorf("%w: %s", fs.ErrPermission, msg)
	}
	return errors.New(msg)
}

func (b *dockerBackend) exec(args ...string) ([]byte, error) {
	return b.run(nil, append([]string{"exec", b.name}, args...)...)
}

// execIn runs a shell command in the directory of the container
func (b *dockerBackend) execIn(dir, command string, timeout time.Duration) (int, string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "docker", "exec", "-w", dir, b.name, "sh", "-c", command)
	out, err := cmd.CombinedOutput()
	var exitErr *exec.ExitError
	switch {
	case err == nil:
		return 0, string(out), nil
	case ctx.Err() != nil:
		return -1, "", ctx.Err()
	case errors.As(err, &exitErr):
		return exitErr.ExitCode(), string(out), nil
	}
	return -1, string(out), dockerErr(err, string(out))
}

type dockerInfo struct {
	name    string
	size    int64
	mode    os.FileMode
	modTime time.Time
}

func (i dockerInfo) Name() string       { return i.name }
func (i dockerInfo) Size() int64        { return i.size }
func (i dockerInfo) Mode() os.FileMode  { return i.mode }
func (i dockerInfo) ModTime() time.Time { return i.modTime }
func (i dockerInfo) IsDir() bool        { return i.mode.IsDir() }
func (i dockerInfo) Sys() any           { return nil }

// nextField cuts the first space separated field from s
func nextField(s string) (string, string) {
	s = strings.TrimLeft(s, " \t")
	field, rest, _ := strings.Cut(s, " ")
	return field, rest
}

func parseLsMode(s string) os.FileMode {
	if len(s) < lsTypeCol {
		return 0
	}
	var mode os.FileMode
	switch s[0] {
	case 'd':
		mode |= os.ModeDir
	case 'l':
		mode |= os.ModeSymlink
	case 'c':
		mode |= os.ModeDevice | os.ModeCharDevice
	case 'b':
		mode |= os.ModeDevice
	case 'p':
		mode |= os.ModeNamedPipe
	case 's':
		mode |= os.ModeSocket
	}
	for i, c := range s[1:lsTypeCol] {
		if strings.ContainsRune("rwxst", c) {
			mode |= 1 << (dockerDirOctal - i)
		}
		switch {
		case i == 2 && (c == 's' || c == 'S'):
			mode |= os.ModeSetuid
		case i == 5 && (c == 's' || c == 'S'):
			mode |= os.ModeSetgid
		case i == 8 && (c == 't' || c == 'T'):
			mode |= os.ModeSticky
		}
	}
	return mode
}

// parseLsLine parses a line of "ls -ln --full-time". The second result is the target of a symlink.
func parseLsLine(line string) (dockerInfo, string, bool) {
	perm, rest := nextField(line)
	if len(perm) < lsTypeCol {
		return dockerInfo{}, "", false
	}
	var size, date, clock, zone string
	for range 2 { // links, owner
		_, rest = nextField(rest)
	}
	_, rest = nextField(rest) // group
	size, rest = nextField(rest)
	if strings.HasSuffix(size, ",") { // devices have "major, minor" instead of the size
		_, rest = nextField(rest)
		size = "0"
	}
	date, rest = nextField(rest)
	clock, rest = nextField(rest)
	zone, rest = nextField(rest)
	if zone == "" || rest == "" {
		return dockerInfo{}, "", false
	}
	n, _ := strconv.ParseInt(size, 10, 64)
	mod, err := time.Parse("2006-01-02 15:04:05 -0700", date+" "+clock+" "+zone)
	if err != nil {
		return dockerInfo{}, "", false
	}
	name, target := rest, ""
	mode := parseLsMode(perm)
	if mode&os.ModeSymlink != 0 {
		name, target, _ = strings.Cut(rest, " -> ")
	}
	return dockerInfo{name: name, size: n, mode: mode, modTime: mod}, target, true
}

// lsArgs are the arguments that produce the same format with GNU ls and with busybox
var lsArgs = []string{"ls", "-ln", "--full-time"} //nolint:gochecknoglobals // const

func (b *dockerBackend) ReadDir(p string) ([]os.FileInfo, error) {
	out, err := b.exec(append(append([]string{}, lsArgs...), "-A", "--", strings.TrimSuffix(p, "/")+"/")...)
	if err != nil {
		return nil, err
	}
	var res []os.FileInfo
	for line := range strings.SplitSeq(string(out), "\n") {
		info, _, ok := parseLsLine(line)
		if !ok || info.name == "." || info.name == ".." {
			continue
		}
		res = append(res, info)
	}
	return res, nil
}

func (b *dockerBackend) stat(p string, follow bool) (os.FileInfo, error) {
	args := append(append([]string{}, lsArgs...), "-d")
	if follow {
		args = append(args, "-L")
	}
	out, err := b.exec(append(args, "--", p)...)
	if err != nil {
		return nil, err
	}
	info, _, ok := parseLsLine(strings.TrimSpace(string(out)))
	if !ok {
		return nil, fmt.Errorf("cannot read the information about %s", p)
	}
	info.name = path.Base(p)
	return info, nil
}

func (b *dockerBackend) Stat(p string) (os.FileInfo, error)  { return b.stat(p, true) }
func (b *dockerBackend) Lstat(p string) (os.FileInfo, error) { return b.stat(p, false) }

// RealPath returns the path as it is, the home directory is the root
func (b *dockerBackend) RealPath(p string) (string, error) {
	if p == "." {
		return "/", nil
	}
	return path.Clean(p), nil
}

func (b *dockerBackend) MkdirAll(p string) error {
	_, err := b.exec("mkdir", "-p", "--", p)
	return err
}

func (b *dockerBackend) RemoveAll(p string) error {
	_, err := b.exec("rm", "-rf", "--", p)
	return err
}

func (b *dockerBackend) Rename(oldPath, newPath string) error {
	_, err := b.exec("mv", "--", oldPath, newPath)
	return err
}

func (b *dockerBackend) Chmod(p string, mode os.FileMode) error {
	_, err := b.exec("chmod", strconv.FormatUint(uint64(mode.Perm()), dockerDirOctal), "--", p)
	return err
}

func (b *dockerBackend) Close() error { return nil }

// put stores the content of a file in the container
func (b *dockerBackend) put(p string, content io.Reader, size int64) error {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	hdr := &tar.Header{Name: path.Base(p), Mode: dockerFilePerm, Size: size, ModTime: time.Now()}
	if err := tw.WriteHeader(hdr); err != nil {
		return err
	}
	if _, err := io.Copy(tw, content); err != nil {
		return err
	}
	if err := tw.Close(); err != nil {
		return err
	}
	_, err := b.run(&buf, "cp", "-", b.name+":"+path.Dir(p))
	return err
}

func (b *dockerBackend) CreateEmpty(p string) error {
	if _, err := b.Lstat(p); err == nil {
		return fs.ErrExist
	}
	return b.put(p, bytes.NewReader(nil), 0)
}

func (b *dockerBackend) Create(p string) (io.WriteCloser, error) {
	tmp, err := os.CreateTemp("", "spf-docker-*")
	if err != nil {
		return nil, err
	}
	return &dockerUpload{b: b, path: p, tmp: tmp}, nil
}

// dockerUpload buffers the data in a temporary file, as the size has to be known up front
type dockerUpload struct {
	b    *dockerBackend
	path string
	tmp  *os.File
}

func (u *dockerUpload) Write(data []byte) (int, error) { return u.tmp.Write(data) }

func (u *dockerUpload) Close() error {
	defer func() {
		_ = u.tmp.Close()
		_ = os.Remove(u.tmp.Name())
	}()
	size, err := u.tmp.Seek(0, io.SeekEnd)
	if err != nil {
		return err
	}
	if _, err = u.tmp.Seek(0, io.SeekStart); err != nil {
		return err
	}
	return u.b.put(u.path, u.tmp, size)
}

type tarFileReader struct {
	io.Reader

	cmd *exec.Cmd
}

func (r tarFileReader) Close() error {
	_ = r.cmd.Process.Kill()
	_ = r.cmd.Wait()
	return nil
}

func (b *dockerBackend) Open(p string) (io.ReadCloser, error) {
	cmd := exec.CommandContext( //nolint:gosec // arguments are passed without a shell
		context.Background(), "docker", "cp", "-L", b.name+":"+p, "-")
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err = cmd.Start(); err != nil {
		return nil, err
	}
	tr := tar.NewReader(out)
	hdr, err := tr.Next()
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		if stderr.Len() > 0 {
			return nil, dockerErr(err, stderr.String())
		}
		return nil, err
	}
	if hdr.Typeflag == tar.TypeDir {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return nil, fmt.Errorf("%s is a directory", p)
	}
	return tarFileReader{Reader: tr, cmd: cmd}, nil
}
