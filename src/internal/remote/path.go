// Package remote lets directories on SSH servers be browsed and modified like local
// ones, over SFTP. A remote location is encoded as a path that survives the filepath
// functions: Root, the "user@host:port" segment, then the absolute path on the server,
// e.g. /.spf-ssh/me@example.com:22/home/me/docs
package remote

import (
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	// Root is the virtual directory that all remote locations live under
	Root        = "/.spf-ssh"
	DefaultPort = 22
	maxPort     = 65535
)

// Host identifies an SSH server and the account used on it
type Host struct {
	User string
	Addr string
	Port int
}

// String returns "user@addr:port"
func (h Host) String() string {
	return h.User + "@" + h.Addr + ":" + strconv.Itoa(h.Port)
}

// Path returns the encoded location of the absolute remote path rel
func (h Host) Path(rel string) string {
	return filepath.Join(Root, h.String(), filepath.FromSlash(path.Clean("/"+rel)))
}

// ParseHost parses "user@addr:port"
func ParseHost(s string) (Host, bool) {
	at := strings.Index(s, "@")
	colon := strings.LastIndex(s, ":")
	if at <= 0 || colon <= at+1 || colon == len(s)-1 {
		return Host{}, false
	}
	port, err := strconv.Atoi(s[colon+1:])
	if err != nil || port <= 0 || port > maxPort {
		return Host{}, false
	}
	return Host{User: s[:at], Addr: s[at+1 : colon], Port: port}, true
}

// Split decodes an encoded location into its host and the absolute path on the server
func Split(p string) (Host, string, bool) {
	p = path.Clean(filepath.ToSlash(p))
	rest, ok := strings.CutPrefix(p, Root+"/")
	if !ok {
		return Host{}, "", false
	}
	segment, rel, _ := strings.Cut(rest, "/")
	h, ok := ParseHost(segment)
	if !ok {
		return Host{}, "", false
	}
	return h, "/" + rel, true
}

// IsPath tells whether p is an encoded remote location
func IsPath(p string) bool {
	_, _, ok := Split(p)
	return ok
}

// Label returns a short human readable form of an encoded location
func Label(p string) string {
	h, rel, ok := Split(p)
	if !ok {
		return p
	}
	return h.User + "@" + h.Addr + ":" + rel
}
