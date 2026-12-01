package viewer

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sync"
)

var (
	siteMu   sync.Mutex            //nolint:gochecknoglobals // shared app state
	siteURLs = map[string]string{} //nolint:gochecknoglobals // shared app state
)

// OpenSite serves the directory of the HTML file with a local web server, and opens the file in an
// app-style window (not a tab of the browser) through it. Relative links to scripts, styles and other
// pages work this way.
// The server listens on the loopback interface only and runs until superfile exits.
func OpenSite(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if _, err = os.Stat(abs); err != nil {
		return err
	}
	base, err := serveDir(filepath.Dir(abs))
	if err != nil {
		return err
	}
	return launch(base + "/" + url.PathEscape(filepath.Base(abs)))
}

// serveDir returns the address of the server of dir, which is started if it is not running
func serveDir(dir string) (string, error) {
	siteMu.Lock()
	defer siteMu.Unlock()
	if base, ok := siteURLs[dir]; ok {
		return base, nil
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0") //nolint:noctx // loopback listener
	if err != nil {
		return "", fmt.Errorf("cannot start web server: %w", err)
	}
	server := &http.Server{Handler: http.FileServer(http.Dir(dir)), ReadHeaderTimeout: readHeaderLimit}
	go func() {
		if err := server.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("web server stopped", "error", err)
		}
	}()
	base := "http://" + ln.Addr().String()
	siteURLs[dir] = base
	return base, nil
}
