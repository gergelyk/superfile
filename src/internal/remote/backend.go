package remote

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"time"

	"github.com/pkg/sftp"
	"github.com/studio-b12/gowebdav"
)

// backend is what a protocol has to provide. All paths are absolute paths on the server.
type backend interface { //nolint:interfacebloat // one method per operation
	ReadDir(p string) ([]os.FileInfo, error)
	Stat(p string) (os.FileInfo, error)
	Lstat(p string) (os.FileInfo, error)
	// RealPath returns the absolute form of p, "." is the home directory
	RealPath(p string) (string, error)
	MkdirAll(p string) error
	// Create opens a file for writing, truncating it
	Create(p string) (io.WriteCloser, error)
	// CreateEmpty creates an empty file, and fails if it exists
	CreateEmpty(p string) error
	Open(p string) (io.ReadCloser, error)
	RemoveAll(p string) error
	Rename(oldPath, newPath string) error
	// Chmod is best effort
	Chmod(p string, mode os.FileMode) error
	Close() error
}

type sftpBackend struct {
	*sftp.Client
}

func (b sftpBackend) MkdirAll(p string) error { return b.Client.MkdirAll(p) }

func (b sftpBackend) Create(p string) (io.WriteCloser, error) {
	return b.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_TRUNC)
}

func (b sftpBackend) CreateEmpty(p string) error {
	f, err := b.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL)
	if err != nil {
		return err
	}
	return f.Close()
}

func (b sftpBackend) Open(p string) (io.ReadCloser, error) { return b.Client.Open(p) }

type davBackend struct {
	c *gowebdav.Client
}

func newDavBackend(h Host, password string) *davBackend {
	u := url.URL{Scheme: h.Scheme, Host: net.JoinHostPort(h.Addr, strconv.Itoa(h.Port))}
	c := gowebdav.NewClient(u.String(), h.User, password)
	c.SetTransport(davTransport())
	return &davBackend{c: c}
}

func (b *davBackend) ReadDir(p string) ([]os.FileInfo, error) { return b.c.ReadDir(p) }

// Stat never returns a nil *File inside a non-nil interface, as the client does on errors
func (b *davBackend) Stat(p string) (os.FileInfo, error) {
	info, err := b.c.Stat(p)
	if err != nil {
		return nil, err
	}
	// The client also returns a nil *File without an error, when the server sends no usable properties
	if f, ok := info.(*gowebdav.File); ok && f == nil {
		return nil, &os.PathError{Op: "stat", Path: p, Err: os.ErrNotExist}
	}
	return info, nil
}

// Lstat is the same as Stat, as there are no symlinks
func (b *davBackend) Lstat(p string) (os.FileInfo, error) { return b.Stat(p) }

// RealPath returns the path as it is, there is no home directory
func (b *davBackend) RealPath(p string) (string, error) { return p, nil }

func (b *davBackend) MkdirAll(p string) error { return b.c.MkdirAll(p, davDirPerm) }

func (b *davBackend) CreateEmpty(p string) error {
	if _, err := b.c.Stat(p); err == nil {
		return fs.ErrExist
	}
	return b.c.Write(p, nil, filePerm)
}

// ReadRange reads up to n bytes from offset off
func (b *davBackend) ReadRange(p string, off, n int64) ([]byte, error) {
	rc, err := b.c.ReadStreamRange(p, off, n)
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(io.LimitReader(rc, n))
}

func (b *davBackend) Open(p string) (io.ReadCloser, error) { return b.c.ReadStream(p) }
func (b *davBackend) RemoveAll(p string) error             { return b.c.RemoveAll(p) }
func (b *davBackend) Rename(oldPath, newPath string) error {
	return b.c.Rename(oldPath, newPath, false)
}

// Chmod does nothing, WebDAV has no permissions
func (b *davBackend) Chmod(string, os.FileMode) error { return nil }
func (b *davBackend) Close() error                    { return nil }

// Create buffers the data in a temporary file, and uploads it on Close. Many servers
// do not accept uploads of unknown length.
func (b *davBackend) Create(p string) (io.WriteCloser, error) {
	tmp, err := os.CreateTemp("", "spf-dav-*")
	if err != nil {
		return nil, err
	}
	return &davUpload{b: b, path: p, tmp: tmp}, nil
}

type davUpload struct {
	b    *davBackend
	path string
	tmp  *os.File
}

func (u *davUpload) Write(data []byte) (int, error) { return u.tmp.Write(data) }

func (u *davUpload) Close() error {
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
	return u.b.c.WriteStreamWithLength(u.path, u.tmp, size, filePerm)
}

// checkDav makes sure the server answers at the path with the given credentials
func checkDav(b *davBackend, p string) error {
	if _, err := b.c.Stat(p); err != nil {
		if gowebdav.IsErrCode(err, httpUnauthorized) {
			return errors.New("authentication failed, check the user and password")
		}
		return err
	}
	return nil
}

func davStatus(err error) int {
	var pe *os.PathError
	if errors.As(err, &pe) {
		var se gowebdav.StatusError
		if errors.As(pe.Err, &se) {
			return se.Status
		}
	}
	return 0
}

const (
	httpUnauthorized = 401
	httpForbidden    = 403
	httpNotFound     = 404
	davDirPerm       = 0o755
)

// davIdleTimeout is how long a request may stay silent
var davIdleTimeout = 60 * time.Second //nolint:gochecknoglobals // adjustable in tests

// wrapDavErr makes the status codes of WebDAV behave like the errors of the os package
func wrapDavErr(err error) error {
	switch davStatus(err) {
	case httpNotFound:
		return fmt.Errorf("%w: %w", fs.ErrNotExist, err)
	case httpUnauthorized, httpForbidden:
		return fmt.Errorf("%w: %w", fs.ErrPermission, err)
	}
	return nil
}

// davTransport limits how long a connection may stay silent while a request is in progress,
// so that a dead network makes requests fail. The duration of a whole transfer is not limited.
func davTransport() *http.Transport {
	t := &http.Transport{Proxy: http.ProxyFromEnvironment, ForceAttemptHTTP2: true}
	dialer := net.Dialer{Timeout: dialTimeout, KeepAlive: keepAliveInterval}
	t.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		c, err := dialer.DialContext(ctx, network, addr)
		if err != nil {
			return nil, err
		}
		return idleConn{Conn: c}, nil
	}
	t.ResponseHeaderTimeout = davIdleTimeout
	return t
}

// idleConn fails reads and writes that make no progress within davIdleTimeout
type idleConn struct{ net.Conn }

func (c idleConn) Read(b []byte) (int, error) {
	_ = c.SetReadDeadline(time.Now().Add(davIdleTimeout))
	return c.Conn.Read(b)
}

func (c idleConn) Write(b []byte) (int, error) {
	_ = c.SetWriteDeadline(time.Now().Add(davIdleTimeout))
	return c.Conn.Write(b)
}
