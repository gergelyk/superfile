// Package remote lets directories on SSH servers (over SFTP) and WebDAV servers be browsed
// and modified like local ones. A remote location is encoded as a path that survives the filepath
// functions: Root, the "user@host:port" segment, then the absolute path on the server,
// e.g. /.spf-ssh/me@example.com:22/home/me/docs
// The segment of a Docker container is "docker:" and its name.
// The segment of a WebDAV server is prefixed with "dav:" or "davs:" (http or https).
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

// Schemes of WebDAV servers. An empty scheme means SSH.
const (
	SchemeHTTP  = "http"
	SchemeHTTPS = "https"

	segmentHTTP  = "dav:"
	segmentHTTPS = "davs:"
)

// Host identifies a remote server and the account used on it. It is an SSH server,
// unless Scheme is set, then it is a WebDAV server reached over that scheme.
type Host struct {
	User   string
	Addr   string
	Port   int
	Scheme string
}

// IsWebDAV tells whether the host is a WebDAV server
func (h Host) IsWebDAV() bool { return h.Scheme == SchemeHTTP || h.Scheme == SchemeHTTPS }

// IsDocker tells whether the host is a container of the local Docker
func (h Host) IsDocker() bool { return h.Scheme == SchemeDocker }

// String returns "user@addr:port". WebDAV hosts have a "dav:" or "davs:" prefix,
// and no "user@" if there is no user.
func (h Host) String() string {
	if h.IsDocker() {
		return segmentDocker + h.Addr
	}
	s := h.Addr + ":" + strconv.Itoa(h.Port)
	if h.User != "" || !h.IsWebDAV() {
		s = h.User + "@" + s
	}
	switch h.Scheme {
	case SchemeHTTP:
		return segmentHTTP + s
	case SchemeHTTPS:
		return segmentHTTPS + s
	}
	return s
}

// Path returns the encoded location of the absolute remote path rel
func (h Host) Path(rel string) string {
	return filepath.Join(Root, h.String(), filepath.FromSlash(path.Clean("/"+rel)))
}

// ParseHost parses the result of Host.String
func ParseHost(s string) (Host, bool) {
	if name, ok := strings.CutPrefix(s, segmentDocker); ok {
		if name == "" || strings.ContainsAny(name, "@/") {
			return Host{}, false
		}
		return ContainerHost(name), true
	}
	scheme := ""
	if rest, ok := strings.CutPrefix(s, segmentHTTPS); ok {
		scheme, s = SchemeHTTPS, rest
	} else if rest, ok = strings.CutPrefix(s, segmentHTTP); ok {
		scheme, s = SchemeHTTP, rest
	}
	at := strings.Index(s, "@")
	colon := strings.LastIndex(s, ":")
	// WebDAV servers can be used without a user
	if at < 0 && scheme != "" {
		at = -1
	} else if at <= 0 {
		return Host{}, false
	}
	if colon <= at+1 || colon == len(s)-1 {
		return Host{}, false
	}
	port, err := strconv.Atoi(s[colon+1:])
	if err != nil || port <= 0 || port > maxPort {
		return Host{}, false
	}
	user := ""
	if at >= 0 {
		user = s[:at]
	}
	return Host{User: user, Addr: s[at+1 : colon], Port: port, Scheme: scheme}, true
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

// Target describes the server of the host, e.g. "ssh:me@example.com:22", "webdav:me@example.com:80"
// or "docker:web-1"
func (h Host) Target() string {
	switch {
	case h.IsDocker():
		return segmentDocker + h.Addr
	case h.IsWebDAV():
		s := h.Addr + ":" + strconv.Itoa(h.Port)
		if h.User != "" {
			s = h.User + "@" + s
		}
		return "webdav:" + s
	}
	return "ssh:" + h.User + "@" + h.Addr + ":" + strconv.Itoa(h.Port)
}

// Label returns the human readable URL of an encoded location, e.g. "ssh://me@example.com:22:/home/me",
// "webdav://me@example.com:80/home" or "docker://web-1:/etc". Other paths are returned as they are.
func Label(p string) string {
	h, rel, ok := Split(p)
	if !ok {
		return p
	}
	switch {
	case h.IsDocker():
		return "docker://" + h.Addr + ":" + rel
	case h.IsWebDAV():
		scheme := "webdav://"
		if h.Scheme == SchemeHTTPS {
			scheme = "webdavs://"
		}
		s := h.Addr + ":" + strconv.Itoa(h.Port)
		if h.User != "" {
			s = h.User + "@" + s
		}
		return scheme + s + rel
	}
	return "ssh://" + h.User + "@" + h.Addr + ":" + strconv.Itoa(h.Port) + ":" + rel
}
