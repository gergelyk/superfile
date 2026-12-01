package remote

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
	"golang.org/x/crypto/ssh/knownhosts"
)

const (
	dialTimeout = 15 * time.Second
	// handshakeTimeout limits the key exchange and the login
	handshakeTimeout = 30 * time.Second
	// keepAliveInterval is how often a live ssh connection is probed, the connection is dropped
	// when a probe is not answered within keepAliveTimeout
	keepAliveInterval = 15 * time.Second
	keepAliveTimeout  = 20 * time.Second
	// sftpStartTimeout limits the start of the sftp subsystem
	sftpStartTimeout = 30 * time.Second
	sshDirPerm       = 0o700
	filePerm         = 0o600
)

var (
	// ErrPasswordRequired means that no key was accepted, and a password is needed
	ErrPasswordRequired = errors.New("password required")
	// ErrTimeout means that the server did not answer in time
	ErrTimeout = errors.New("timed out")
	// ErrNotConnected means that there is no live connection to the host
	ErrNotConnected = errors.New("not connected")
)

// UnknownHostError is returned when the server is not in known_hosts. The caller
// should show Fingerprint to the user and call TrustHost if it is accepted.
type UnknownHostError struct {
	Hostname    string
	Fingerprint string
	key         ssh.PublicKey
}

func (e *UnknownHostError) Error() string {
	return fmt.Sprintf("the authenticity of host %s cannot be established (%s)", e.Hostname, e.Fingerprint)
}

type session struct {
	// ssh is nil for WebDAV
	ssh *ssh.Client
	be  backend
}

var (
	mu       sync.Mutex            //nolint:gochecknoglobals // shared app state
	sessions = map[Host]*session{} //nolint:gochecknoglobals // shared app state
)

// Connected tells whether there is a live connection to the host
func Connected(h Host) bool {
	mu.Lock()
	defer mu.Unlock()
	return sessions[h] != nil
}

// Connect opens a connection to the host. Keys from the ssh agent and the default key
// files are tried first. The password is only used for this call and is never stored.
// Without a password, ErrPasswordRequired is returned if the keys are not accepted.
func Connect(h Host, password string) error {
	if Connected(h) {
		return nil
	}
	var unknown *UnknownHostError
	hostKey, err := hostKeyCallback(&unknown)
	if err != nil {
		return err
	}
	auth, closeAgent := authMethods(password)
	defer closeAgent()
	if len(auth) == 0 {
		return ErrPasswordRequired
	}
	cfg := &ssh.ClientConfig{
		User:            h.User,
		Auth:            auth,
		HostKeyCallback: hostKey,
		Timeout:         dialTimeout,
	}
	client, err := dialSSH(net.JoinHostPort(h.Addr, strconv.Itoa(h.Port)), cfg)
	if err != nil {
		if unknown != nil {
			return unknown
		}
		if password == "" && isAuthError(err) {
			return ErrPasswordRequired
		}
		return err
	}
	sc, err := newSFTPClient(client)
	if err != nil {
		_ = client.Close()
		return fmt.Errorf("cannot start sftp: %w", err)
	}
	mu.Lock()
	sessions[h] = &session{ssh: client, be: sftpBackend{sc}}
	mu.Unlock()
	go watchConnection(h, client)
	invalidate()
	return nil
}

// watchConnection probes the connection, so that a dead network makes pending transfers fail
// instead of hanging. Once the connection is gone, the session is forgotten.
func watchConnection(h Host, client *ssh.Client) {
	done := make(chan struct{})
	go func() {
		_ = client.Wait()
		close(done)
	}()
	ticker := time.NewTicker(keepAliveInterval)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			forget(h, client)
			return
		case <-ticker.C:
			reply := make(chan error, 1)
			go func() {
				_, _, err := client.SendRequest("keepalive@openssh.com", true, nil)
				reply <- err
			}()
			select {
			case err := <-reply:
				if err != nil {
					_ = client.Close()
				}
			case <-time.After(keepAliveTimeout):
				_ = client.Close()
			case <-done:
			}
		}
	}
}

// forget removes the session of the host if it still uses the closed client
func forget(h Host, client *ssh.Client) {
	mu.Lock()
	s := sessions[h]
	if s == nil || s.ssh != client {
		mu.Unlock()
		return
	}
	delete(sessions, h)
	mu.Unlock()
	_ = s.be.Close()
	invalidate()
}

// ConnectDAV connects to a WebDAV server. The password is kept in memory for the requests
// until the host is disconnected. p is a path on the server that must be accessible, it
// is used to check the credentials.
func ConnectDAV(h Host, password, p string) error {
	if Connected(h) {
		return nil
	}
	b := newDavBackend(h, password)
	if err := checkDav(b, p); err != nil {
		return err
	}
	mu.Lock()
	sessions[h] = &session{be: b}
	mu.Unlock()
	invalidate()
	return nil
}

// dialSSH connects and logs in. Unlike ssh.Dial, the timeout covers the whole handshake and not only
// the TCP connection, so a server that accepts connections but does not answer cannot hang it.
func dialSSH(addr string, cfg *ssh.ClientConfig) (*ssh.Client, error) {
	dialer := net.Dialer{Timeout: dialTimeout, KeepAlive: keepAliveInterval}
	conn, err := dialer.DialContext(context.Background(), "tcp", addr)
	if err != nil {
		return nil, err
	}
	if err = conn.SetDeadline(time.Now().Add(handshakeTimeout)); err != nil {
		_ = conn.Close()
		return nil, err
	}
	c, chans, reqs, err := ssh.NewClientConn(conn, addr, cfg)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	if err = conn.SetDeadline(time.Time{}); err != nil {
		_ = c.Close()
		return nil, err
	}
	return ssh.NewClient(c, chans, reqs), nil
}

// newSFTPClient starts the sftp subsystem, giving up after sftpStartTimeout
func newSFTPClient(client *ssh.Client) (*sftp.Client, error) {
	type result struct {
		sc  *sftp.Client
		err error
	}
	done := make(chan result, 1)
	go func() {
		sc, err := sftp.NewClient(client)
		done <- result{sc, err}
	}()
	select {
	case r := <-done:
		return r.sc, r.err
	case <-time.After(sftpStartTimeout):
		_ = client.Close()
		return nil, fmt.Errorf("%w: no answer in %s", ErrTimeout, sftpStartTimeout)
	}
}

func isAuthError(err error) bool {
	msg := err.Error()
	return strings.Contains(msg, "unable to authenticate") || strings.Contains(msg, "no supported methods remain")
}

// TrustHost records the key of a host in known_hosts
func TrustHost(e *UnknownHostError) error {
	path, err := knownHostsPath()
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, filePerm)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = fmt.Fprintln(f, knownhosts.Line([]string{knownhosts.Normalize(e.Hostname)}, e.key))
	return err
}

func knownHostsPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, ".ssh")
	if err = os.MkdirAll(dir, sshDirPerm); err != nil {
		return "", err
	}
	path := filepath.Join(dir, "known_hosts")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDONLY, filePerm)
	if err != nil {
		return "", err
	}
	return path, f.Close()
}

func hostKeyCallback(unknown **UnknownHostError) (ssh.HostKeyCallback, error) {
	path, err := knownHostsPath()
	if err != nil {
		return nil, fmt.Errorf("cannot read known_hosts: %w", err)
	}
	check, err := knownhosts.New(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read known_hosts: %w", err)
	}
	return func(hostname string, remote net.Addr, key ssh.PublicKey) error {
		err := check(hostname, remote, key)
		var keyErr *knownhosts.KeyError
		if errors.As(err, &keyErr) {
			if len(keyErr.Want) == 0 {
				*unknown = &UnknownHostError{
					Hostname:    hostname,
					Fingerprint: ssh.FingerprintSHA256(key),
					key:         key,
				}
				return *unknown
			}
			return fmt.Errorf("the host key of %s has changed, this could be a man-in-the-middle attack", hostname)
		}
		return err
	}, nil
}

// authMethods returns the methods to try: the ssh agent, the unencrypted default key
// files and, if given, the password
func authMethods(password string) ([]ssh.AuthMethod, func()) {
	var methods []ssh.AuthMethod
	closer := func() {}
	// Keys of the agent are not tried again from their files, every attempt costs a round trip
	inAgent := map[string]bool{}
	if sock := os.Getenv("SSH_AUTH_SOCK"); sock != "" {
		if conn, err := net.Dial("unix", sock); err == nil { //nolint:gosec,noctx // reviewed
			ag := agent.NewClient(conn)
			methods = append(methods, ssh.PublicKeysCallback(ag.Signers))
			closer = func() { _ = conn.Close() }
			if keys, listErr := ag.List(); listErr == nil {
				for _, k := range keys {
					inAgent[string(k.Marshal())] = true
				}
			}
		}
	}
	signers := slices.DeleteFunc(keyFileSigners(), func(s ssh.Signer) bool {
		return inAgent[string(s.PublicKey().Marshal())]
	})
	if len(signers) > 0 {
		methods = append(methods, ssh.PublicKeys(signers...))
	}
	if password != "" {
		methods = append(methods, ssh.Password(password),
			ssh.KeyboardInteractive(func(_, _ string, questions []string, _ []bool) ([]string, error) {
				answers := make([]string, len(questions))
				for i := range answers {
					answers[i] = password
				}
				return answers, nil
			}))
	}
	return methods, closer
}

func keyFileSigners() []ssh.Signer {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	var signers []ssh.Signer
	for _, name := range []string{"id_ed25519", "id_ecdsa", "id_rsa"} {
		data, err := os.ReadFile(filepath.Join(home, ".ssh", name))
		if err != nil {
			continue
		}
		// Keys protected by a passphrase are skipped here. The agent can still offer them.
		if signer, err := ssh.ParsePrivateKey(data); err == nil {
			signers = append(signers, signer)
		}
	}
	return signers
}

func client(h Host) (backend, error) {
	// Containers need no password, so they are connected when they are needed
	if h.IsDocker() {
		if err := ConnectDocker(h); err != nil {
			return nil, err
		}
	}
	mu.Lock()
	defer mu.Unlock()
	s := sessions[h]
	if s == nil {
		return nil, fmt.Errorf("%w: %s", ErrNotConnected, h)
	}
	return s.be, nil
}

// Disconnect closes the connection to the host
func Disconnect(h Host) {
	mu.Lock()
	s := sessions[h]
	delete(sessions, h)
	mu.Unlock()
	if s != nil {
		_ = s.be.Close()
		if s.ssh != nil {
			_ = s.ssh.Close()
		}
	}
	invalidate()
}

// CloseAll closes all connections
func CloseAll() {
	mu.Lock()
	hosts := make([]Host, 0, len(sessions))
	for h := range sessions {
		hosts = append(hosts, h)
	}
	mu.Unlock()
	for _, h := range hosts {
		Disconnect(h)
	}
}

// wrapErr makes errors from sftp and WebDAV behave like the ones from the os package
func wrapErr(h Host, err error) error {
	if err == nil {
		return nil
	}
	if h.IsDocker() {
		if errors.Is(err, ErrNotConnected) {
			Disconnect(h)
		}
		return err
	}
	if h.IsWebDAV() {
		if davStatus(err) != 0 {
			if wrapped := wrapDavErr(err); wrapped != nil {
				return wrapped
			}
			return err
		}
		return wrapNetErr(h, err)
	}
	var status *sftp.StatusError
	if errors.As(err, &status) {
		switch status.FxCode() { //nolint:exhaustive // other codes are reported as they are
		case sftp.ErrSSHFxNoSuchFile:
			return fmt.Errorf("%w: %w", fs.ErrNotExist, err)
		case sftp.ErrSSHFxPermissionDenied:
			return fmt.Errorf("%w: %w", fs.ErrPermission, err)
		}
		return err
	}
	return wrapNetErr(h, err)
}

func wrapNetErr(h Host, err error) error {
	var netErr net.Error
	if errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed) || errors.As(err, &netErr) ||
		strings.Contains(err.Error(), "connection lost") {
		Disconnect(h)
		return fmt.Errorf("%w: %w", ErrNotConnected, err)
	}
	return err
}
