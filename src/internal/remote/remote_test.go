package remote

import (
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/pkg/sftp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/ssh"
	"golang.org/x/net/webdav"
)

const testPassword = "secret"

// startServer runs an in-process SSH server with an sftp subsystem on the local disk
func startServer(t *testing.T) Host {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	signer, err := ssh.NewSignerFromKey(priv)
	require.NoError(t, err)
	cfg := &ssh.ServerConfig{
		PasswordCallback: func(_ ssh.ConnMetadata, pw []byte) (*ssh.Permissions, error) {
			if string(pw) == testPassword {
				return nil, nil //nolint:nilnil // valid test result
			}
			return nil, errors.New("wrong password")
		},
	}
	cfg.AddHostKey(signer)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go serveConn(conn, cfg)
		}
	}()
	addr, ok := ln.Addr().(*net.TCPAddr)
	require.True(t, ok)
	return Host{User: "tester", Addr: "127.0.0.1", Port: addr.Port}
}

func serveConn(conn net.Conn, cfg *ssh.ServerConfig) {
	_, chans, reqs, err := ssh.NewServerConn(conn, cfg)
	if err != nil {
		return
	}
	go ssh.DiscardRequests(reqs)
	for newCh := range chans {
		if newCh.ChannelType() != "session" {
			_ = newCh.Reject(ssh.UnknownChannelType, "unsupported")
			continue
		}
		ch, chReqs, err := newCh.Accept()
		if err != nil {
			continue
		}
		go func() {
			for req := range chReqs {
				ok := req.Type == "subsystem" && len(req.Payload) > 4 && string(req.Payload[4:]) == "sftp"
				_ = req.Reply(ok, nil)
				if ok {
					srv, err := sftp.NewServer(ch)
					if err == nil {
						_ = srv.Serve()
					}
					_ = ch.Close()
				}
			}
		}()
	}
}

func setup(t *testing.T) Host {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", os.Getenv("HOME"))
	t.Setenv("SSH_AUTH_SOCK", "")
	h := startServer(t)

	// Without keys, a password is needed
	require.ErrorIs(t, Connect(h, ""), ErrPasswordRequired)

	// The host is not known yet
	var unknown *UnknownHostError
	require.ErrorAs(t, Connect(h, testPassword), &unknown)
	require.NoError(t, TrustHost(unknown))

	require.Error(t, Connect(h, "wrong"))
	require.NoError(t, Connect(h, testPassword))
	t.Cleanup(CloseAll)
	return h
}

func TestSplitAndPath(t *testing.T) {
	h := Host{User: "me", Addr: "example.com", Port: 2222}
	p := h.Path("/var/www")
	assert.Equal(t, "/.spf-ssh/me@example.com:2222/var/www", filepath.ToSlash(p))

	got, rel, ok := Split(filepath.Join(p, "a", "..", "b"))
	assert.True(t, ok)
	assert.Equal(t, h, got)
	assert.Equal(t, "/var/www/b", rel)

	got, rel, ok = Split(h.Path("/"))
	assert.True(t, ok)
	assert.Equal(t, h, got)
	assert.Equal(t, "/", rel)

	assert.False(t, IsPath("/home/me"))
	assert.False(t, IsPath(Root))
	assert.False(t, IsPath(Root+"/not-a-host/x"))
}

func TestFilesystemAndTransfers(t *testing.T) {
	h := setup(t)
	dir := t.TempDir()
	remoteDir := h.Path(dir)

	home, err := Home(h)
	require.NoError(t, err)
	assert.True(t, IsPath(home))

	require.NoError(t, MkdirAll(filepath.Join(remoteDir, "a", "b")))
	require.NoError(t, CreateFile(filepath.Join(remoteDir, "a", "empty.txt")))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a", "b", "data.txt"), []byte("hello"), 0o600))

	entries, err := ReadDir(filepath.Join(remoteDir, "a"))
	require.NoError(t, err)
	names := []string{}
	for _, e := range entries {
		names = append(names, e.Name())
	}
	assert.ElementsMatch(t, []string{"b", "empty.txt"}, names)

	_, err = Stat(filepath.Join(remoteDir, "missing"))
	require.ErrorIs(t, err, os.ErrNotExist)

	// download a directory
	local := filepath.Join(t.TempDir(), "copy")
	var copied []string
	require.NoError(t, Copy(filepath.Join(remoteDir, "a"), local, func(n string) { copied = append(copied, n) }, nil))
	assert.ElementsMatch(t, []string{"data.txt", "empty.txt"}, copied)
	content, err := os.ReadFile(filepath.Join(local, "b", "data.txt"))
	require.NoError(t, err)
	assert.Equal(t, "hello", string(content))

	// upload, and count
	up := filepath.Join(remoteDir, "uploaded")
	require.NoError(t, Copy(local, up, nil, nil))
	n, err := CountFiles(up)
	require.NoError(t, err)
	assert.Equal(t, 2, n)

	// a cancelled copy stops and leaves nothing behind
	stopped := filepath.Join(remoteDir, "stopped")
	require.ErrorIs(t, Copy(local, stopped, nil, func() bool { return true }), ErrCancelled)
	assert.False(t, Exists(stopped))

	// rename within the host, and between hosts' local side
	moved := filepath.Join(remoteDir, "moved")
	require.NoError(t, Move(up, moved, nil, nil))
	assert.False(t, Exists(up))
	assert.True(t, Exists(filepath.Join(moved, "b", "data.txt")))

	// edit a downloaded file and push it back
	file := filepath.Join(moved, "b", "data.txt")
	tmp, err := Materialize(file)
	require.NoError(t, err)
	changed, err := PushIfChanged(tmp)
	require.NoError(t, err)
	assert.False(t, changed)
	require.NoError(t, os.WriteFile(tmp, []byte("edited!"), 0o600))
	changed, err = PushIfChanged(tmp)
	require.NoError(t, err)
	assert.True(t, changed)
	content, err = os.ReadFile(filepath.Join(dir, "moved", "b", "data.txt"))
	require.NoError(t, err)
	assert.Equal(t, "edited!", string(content))

	require.NoError(t, RemoveAll(moved))
	assert.False(t, Exists(moved))
	require.Error(t, RemoveAll(h.Path("/")))

	Disconnect(h)
	_, err = ReadDir(remoteDir)
	require.ErrorIs(t, err, ErrNotConnected)
}

func TestReadDirCachedDoesNotBlock(t *testing.T) {
	h := setup(t)
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "f.txt"), []byte("x"), 0o600))

	updated := make(chan struct{}, 1)
	SetNotifier(func() {
		select {
		case updated <- struct{}{}:
		default:
		}
	})
	t.Cleanup(func() { SetNotifier(nil) })

	_, err := ReadDirCached(h.Path(dir))
	require.ErrorIs(t, err, ErrLoading)

	select {
	case <-updated:
	case <-time.After(5 * time.Second):
		t.Fatal("no notification after background load")
	}
	entries, err := ReadDirCached(h.Path(dir))
	require.NoError(t, err)
	require.Len(t, entries, 1)
}

func TestWebDAVHostPath(t *testing.T) {
	h := Host{User: "me", Addr: "example.com", Port: 443, Scheme: SchemeHTTPS}
	got, rel, ok := Split(h.Path("/dav/files"))
	assert.True(t, ok)
	assert.Equal(t, h, got)
	assert.Equal(t, "/dav/files", rel)

	anon := Host{Addr: "localhost", Port: 8080, Scheme: SchemeHTTP}
	got, _, ok = Split(anon.Path("/"))
	assert.True(t, ok)
	assert.Equal(t, anon, got)
	assert.Equal(t, "webdav://localhost:8080/x", Label(anon.Path("/x")))
}

func TestWebDAVFilesystemAndTransfers(t *testing.T) {
	root := t.TempDir()
	srv := httptest.NewServer(&webdav.Handler{FileSystem: webdav.Dir(root), LockSystem: webdav.NewMemLS()})
	t.Cleanup(srv.Close)
	u, err := url.Parse(srv.URL)
	require.NoError(t, err)
	port, err := strconv.Atoi(u.Port())
	require.NoError(t, err)
	h := Host{Addr: u.Hostname(), Port: port, Scheme: SchemeHTTP}
	require.NoError(t, ConnectDAV(h, "", "/"))
	t.Cleanup(func() { Disconnect(h) })
	ClearCache()

	home, err := Home(h)
	require.NoError(t, err)
	assert.Equal(t, h.Path("/"), home)

	require.NoError(t, MkdirAll(h.Path("/a/b")))
	require.NoError(t, CreateFile(h.Path("/a/empty.txt")))
	require.Error(t, CreateFile(h.Path("/a/empty.txt")))
	be, err := client(h)
	require.NoError(t, err)
	missing, err := be.Stat("/missing")
	require.Error(t, err)
	assert.Nil(t, missing, "a failed stat must not return a typed nil")
	_, err = Stat(h.Path("/missing"))
	require.ErrorIs(t, err, os.ErrNotExist)

	src := filepath.Join(t.TempDir(), "data.txt")
	require.NoError(t, os.WriteFile(src, []byte("hello"), 0o600))
	require.NoError(t, Copy(src, h.Path("/a/b/data.txt"), nil, nil))
	content, err := os.ReadFile(filepath.Join(root, "a", "b", "data.txt"))
	require.NoError(t, err)
	assert.Equal(t, "hello", string(content))

	local := filepath.Join(t.TempDir(), "copy")
	require.NoError(t, Copy(h.Path("/a"), local, nil, nil))
	content, err = os.ReadFile(filepath.Join(local, "b", "data.txt"))
	require.NoError(t, err)
	assert.Equal(t, "hello", string(content))

	require.NoError(t, Move(h.Path("/a/b"), h.Path("/moved"), nil, nil))
	assert.False(t, Exists(h.Path("/a/b")))
	assert.True(t, Exists(h.Path("/moved/data.txt")))

	require.NoError(t, RemoveAll(h.Path("/moved")))
	assert.False(t, Exists(h.Path("/moved")))

	_, _, err = Exec(h.Path("/"), "true", time.Second)
	require.Error(t, err)
}

func TestDavStalledTransferFails(t *testing.T) {
	old := davIdleTimeout
	davIdleTimeout = 300 * time.Millisecond
	t.Cleanup(func() { davIdleTimeout = old })
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "1000")
		_, _ = w.Write([]byte("start"))
		w.(http.Flusher).Flush()
		<-release
	}))
	t.Cleanup(func() { close(release); srv.Close() })
	u, err := url.Parse(srv.URL)
	require.NoError(t, err)
	port, err := strconv.Atoi(u.Port())
	require.NoError(t, err)
	b := newDavBackend(Host{Addr: u.Hostname(), Port: port, Scheme: SchemeHTTP}, "")
	rc, err := b.Open("/x")
	require.NoError(t, err)
	defer rc.Close()
	_, err = io.ReadAll(rc)
	require.Error(t, err)
}
