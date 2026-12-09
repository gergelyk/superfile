// Package viewer shows files in a browser window. A local HTTP server renders
// text files with syntax highlighting, images, and Excalidraw, Mermaid and
// draw.io diagrams. Diagram renderers are loaded from a CDN on demand.
package viewer

import (
	"bytes"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/alecthomas/chroma/v2"
	chromahtml "github.com/alecthomas/chroma/v2/formatters/html"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/styles"

	"github.com/yorukot/superfile/src/internal/archive"
	"github.com/yorukot/superfile/src/pkg/thumbs"
)

const (
	maxTextSize     = 5 << 20
	binarySniffSize = 8000
	tokenBytes      = 16
	readHeaderLimit = 5 * time.Second
)

type kind int

const (
	kindText kind = iota
	kindImage
	kindExcalidraw
	kindMermaid
	kindDrawio
	kindMarkdown
	kindHTML
	kindSVG
	kindJSON
	kindPDF
	kindCSV
	kindTSV
)

var imageExts = map[string]bool{ //nolint:gochecknoglobals // shared app state
	".jpg": true, ".jpeg": true, ".png": true, ".gif": true, ".svg": true,
	".webp": true, ".bmp": true, ".ico": true, ".avif": true,
}

// ErrNotViewable is returned for binary or oversized files.
var ErrNotViewable = errors.New("file cannot be viewed")

func detectKind(path string) kind {
	ext := strings.ToLower(filepath.Ext(path))
	switch {
	case ext == ".svg":
		return kindSVG
	case imageExts[ext]:
		return kindImage
	case ext == ".excalidraw":
		return kindExcalidraw
	case ext == ".mmd" || ext == ".mermaid":
		return kindMermaid
	case ext == ".pdf":
		return kindPDF
	case ext == ".csv":
		return kindCSV
	case ext == ".tsv":
		return kindTSV
	case ext == ".json":
		return kindJSON
	case ext == ".md" || ext == ".markdown":
		return kindMarkdown
	case ext == ".html" || ext == ".htm":
		return kindHTML
	case ext == ".drawio" || ext == ".dio":
		return kindDrawio
	default:
		return kindText
	}
}

var (
	mu      sync.Mutex           //nolint:gochecknoglobals // shared app state
	srv     *http.Server         //nolint:gochecknoglobals // shared app state
	baseURL string               //nolint:gochecknoglobals // shared app state
	tokens  = map[string]entry{} //nolint:gochecknoglobals // shared app state
)

// Choice is an editor that can be launched from the viewer window.
type Choice struct {
	Name   string
	Launch func(path string) error
}

var editHandler func(path string) //nolint:gochecknoglobals // shared app state

// SetEditHandler sets the function called, from another goroutine, when e is pressed in a
// viewer window. It should open the file with the default editor.
func SetEditHandler(fn func(path string)) {
	mu.Lock()
	editHandler = fn
	mu.Unlock()
}

var (
	navHandler    func(delta int) (string, error) //nolint:gochecknoglobals // shared app state
	selectHandler func(toggle bool) bool          //nolint:gochecknoglobals // shared app state
)

// SetNavHandler sets the function called when up or down is pressed in a viewer window. It moves
// the cursor of the file panel by delta files and returns the address of the viewer page of the
// new file, or an empty string if there is none.
func SetNavHandler(fn func(delta int) (string, error)) {
	mu.Lock()
	navHandler = fn
	mu.Unlock()
}

// SetSelectHandler sets the function called when space is pressed in a viewer window. It toggles
// the selection of the focused item of the file panel when toggle is set. It returns whether
// the item is selected.
func SetSelectHandler(fn func(toggle bool) bool) {
	mu.Lock()
	selectHandler = fn
	mu.Unlock()
}

var actionHandler func(action string) //nolint:gochecknoglobals // shared app state

// SetActionHandler sets the function called when a copy or move key is pressed in a viewer
// window. The action is "copy-next", "move-next", "do-copy:N" or "do-move:N", where N is a panel number.
func SetActionHandler(fn func(action string)) {
	mu.Lock()
	actionHandler = fn
	mu.Unlock()
}

type entry struct {
	path    string
	editors []Choice
	// doc is a complete page that is served as it is, instead of rendering path
	doc string
	// table is the shown name of a table or view of the SQLite database path
	table string
	// database is set for the page that lists the tables of the SQLite database path
	database bool
}

// Open serves path and opens it in a browser window. Pressing E or F4 in the
// window launches one of the editors, and e the default editor. The window closes
// after that.
func Open(path string, editors []Choice) error {
	url, err := URL(path, editors)
	if err != nil {
		return err
	}
	return launch(url)
}

// OpenPage opens a page with the given body in a browser window
func OpenPage(title, body string) error {
	mu.Lock()
	defer mu.Unlock()
	if srv == nil {
		if err := startServer(); err != nil {
			return err
		}
	}
	buf := make([]byte, tokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return err
	}
	token := hex.EncodeToString(buf)
	tokens[token] = entry{doc: page(title, body)}
	return launch(baseURL + "/v/" + token)
}

// URL registers path with the local server (starting it if needed) and
// returns the address of its viewer page.
func URL(path string, editors []Choice) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if db, table, ok := archive.SQLiteTable(abs); ok {
		return register(entry{path: db, table: table, editors: editors})
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", err
	}
	if archive.IsSQLiteName(abs) && !info.IsDir() {
		if _, _, dbErr := archive.SQLiteTables(abs); dbErr == nil {
			return register(entry{path: abs, database: true, editors: editors})
		}
	}
	if info.IsDir() {
		return "", fmt.Errorf("%w: %s is a directory", ErrNotViewable, abs)
	}

	return register(entry{path: abs, editors: editors})
}

func register(e entry) (string, error) {
	mu.Lock()
	defer mu.Unlock()
	if srv == nil {
		if err := startServer(); err != nil {
			return "", err
		}
	}
	buf := make([]byte, tokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	token := hex.EncodeToString(buf)
	tokens[token] = e
	return baseURL + "/v/" + token, nil
}

//go:embed icon.png
var iconPNG []byte

// handleIcon serves the application icon, used by the window manager for the viewer window.
func handleIcon(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "max-age=86400")
	_, _ = w.Write(iconPNG)
}

// startServer must be called with mu held.
func startServer() error {
	ln, err := net.Listen("tcp", "127.0.0.1:0") //nolint:noctx // loopback listener
	if err != nil {
		return err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/icon.png", handleIcon)
	mux.HandleFunc("/v/", handlePage)
	mux.HandleFunc("/raw/", handleRaw)
	mux.HandleFunc("/rel/", handleRel)
	mux.HandleFunc("/edit/", handleEdit)
	mux.HandleFunc("/default-edit/", handleDefaultEdit)
	mux.HandleFunc("/nav/", handleNav)
	mux.HandleFunc("/select/", handleSelect)
	mux.HandleFunc("/action/", handleAction)
	mux.HandleFunc("/hex/", handleHex)
	mux.HandleFunc("/images/", handleImages)
	mux.HandleFunc("/map/", handleMap)
	mux.HandleFunc("/goto/", handleGoto)
	mux.HandleFunc("/thumb/", handleThumb)
	mux.HandleFunc("/dbgoto/", handleDBGoto)
	mux.HandleFunc("/dbopen/", handleDBOpen)
	srv = &http.Server{Handler: mux, ReadHeaderTimeout: readHeaderLimit}
	baseURL = "http://" + ln.Addr().String()
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("viewer server stopped", "error", err)
		}
	}()
	return nil
}

func lookup(r *http.Request, prefix string) (entry, string, bool) {
	mu.Lock()
	defer mu.Unlock()
	token := strings.TrimPrefix(r.URL.Path, prefix)
	e, ok := tokens[token]
	return e, token, ok
}

func handleRaw(w http.ResponseWriter, r *http.Request) {
	e, _, ok := lookup(r, "/raw/")
	if !ok {
		http.NotFound(w, r)
		return
	}
	path := e.path
	if detectKind(path) == kindImage && r.URL.Query().Get("orig") != "1" {
		path = thumbs.Lookup(path)
	}
	if ct := mime.TypeByExtension(strings.ToLower(filepath.Ext(path))); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	if strings.EqualFold(filepath.Ext(path), ".svg") {
		// Prevent scripts inside an SVG from running
		w.Header().Set("Content-Security-Policy", "script-src 'none'")
	}
	http.ServeFile(w, r, path)
}

// handleRel serves images referenced by relative paths from a Markdown file. Only image files
// below the directory of the Markdown file are served.
func handleRel(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/rel/")
	token, rel, found := strings.Cut(rest, "/")
	mu.Lock()
	e, ok := tokens[token]
	mu.Unlock()
	if !ok || !found || rel == "" {
		http.NotFound(w, r)
		return
	}
	dir := filepath.Dir(e.path)
	path := filepath.Join(dir, filepath.FromSlash(rel))
	if !strings.HasPrefix(path, dir+string(filepath.Separator)) || !imageExts[strings.ToLower(filepath.Ext(path))] {
		http.NotFound(w, r)
		return
	}
	if ct := mime.TypeByExtension(strings.ToLower(filepath.Ext(path))); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	w.Header().Set("Content-Security-Policy", "script-src 'none'")
	http.ServeFile(w, r, path) //nolint:gosec // confined to the Markdown file's directory above
}

func handleEdit(w http.ResponseWriter, r *http.Request) {
	e, _, ok := lookup(r, "/edit/")
	if !ok || r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	i, err := strconv.Atoi(r.URL.Query().Get("i"))
	if err != nil || i < 0 || i >= len(e.editors) {
		http.Error(w, "unknown editor", http.StatusBadRequest)
		return
	}
	if err := e.editors[i].Launch(e.path); err != nil {
		slog.Error("cannot launch editor", "editor", e.editors[i].Name, "error", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func handleDefaultEdit(w http.ResponseWriter, r *http.Request) {
	e, _, ok := lookup(r, "/default-edit/")
	mu.Lock()
	fn := editHandler
	mu.Unlock()
	if !ok || r.Method != http.MethodPost || fn == nil {
		http.NotFound(w, r)
		return
	}
	fn(e.path)
}

func handleNav(w http.ResponseWriter, r *http.Request) {
	_, _, ok := lookup(r, "/nav/")
	mu.Lock()
	fn := navHandler
	mu.Unlock()
	delta, err := strconv.Atoi(r.URL.Query().Get("d"))
	if !ok || r.Method != http.MethodPost || fn == nil || err != nil {
		http.NotFound(w, r)
		return
	}
	url, err := fn(delta)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	_, _ = w.Write([]byte(url))
}

func handleAction(w http.ResponseWriter, r *http.Request) {
	_, _, ok := lookup(r, "/action/")
	mu.Lock()
	fn := actionHandler
	mu.Unlock()
	if !ok || r.Method != http.MethodPost || fn == nil {
		http.NotFound(w, r)
		return
	}
	fn(r.URL.Query().Get("a"))
}

func handleSelect(w http.ResponseWriter, r *http.Request) {
	_, _, ok := lookup(r, "/select/")
	mu.Lock()
	fn := selectHandler
	mu.Unlock()
	if !ok || r.Method != http.MethodPost || fn == nil {
		http.NotFound(w, r)
		return
	}
	if fn(r.URL.Query().Get("toggle") == "1") {
		_, _ = w.Write([]byte("1"))
	}
}

func handlePage(w http.ResponseWriter, r *http.Request) {
	e, token, ok := lookup(r, "/v/")
	if !ok {
		http.NotFound(w, r)
		return
	}
	if e.doc != "" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(e.doc))
		return
	}
	var body string
	var err error
	switch {
	case e.database:
		body, err = renderDBIndex(e, token)
	case e.table != "":
		body, err = renderDBPage(e, token, r)
	default:
		body, err = RenderPage(e.path, token, e.editors)
	}
	if err != nil {
		body = page(filepath.Base(e.path), `<p class="err">`+html.EscapeString(err.Error())+`</p>`+
			editorUI(token, e.editors))
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(body)) //nolint:gosec // reviewed
}

func renderDBPage(e entry, token string, r *http.Request) (string, error) {
	pageNo, _ := strconv.Atoi(r.URL.Query().Get("p"))
	body, _, err := renderTable(e.path, e.table, pageNo, token)
	if err != nil {
		return "", err
	}
	return page(e.table+" - "+filepath.Base(e.path), body+editorUI(token, e.editors)), nil
}

// RenderPage builds the HTML page for path. token identifies the file on the
// local server (used for raw contents and the editor endpoint).
func RenderPage(path, token string, editors []Choice) (string, error) {
	body, err := renderBody(path, "/raw/"+token)
	if err != nil {
		return "", err
	}
	return page(filepath.Base(path), body+editorUI(token, editors)), nil
}

// imageBody shows the image from its thumbnail if there is one. The original is used when zooming in.
func imageBody(path, rawURL string) string {
	src := html.EscapeString(rawURL)
	extra := ""
	if thumbs.Lookup(path) != path {
		extra = ` data-thumb="` + src + `" data-full="` + src + `?orig=1"`
	}
	return centered(`<img class="img" src="` + src + `"` + extra +
		` alt="` + html.EscapeString(filepath.Base(path)) + `">`)
}

func renderBody(path, rawURL string) (string, error) {
	name := filepath.Base(path)
	k := detectKind(path)
	if k == kindImage {
		return imageBody(path, rawURL), nil
	}

	if k == kindPDF {
		return `<div id="pdf" data-src="` + html.EscapeString(rawURL) + `">Loading...</div>` + pdfScript, nil
	}

	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	sniff := make([]byte, binarySniffSize)
	n, err := io.ReadFull(f, sniff)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return "", err
	}
	if bytes.IndexByte(sniff[:n], 0) >= 0 {
		return hexPage(f, strings.Replace(rawURL, "/raw/", "/hex/", 1))
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil { //nolint:govet // intentional err shadow
		return "", err
	}
	data, err := io.ReadAll(io.LimitReader(f, maxTextSize+1))
	if err != nil {
		return "", err
	}
	if len(data) > maxTextSize {
		return "", fmt.Errorf("%w: larger than %d MB", ErrNotViewable, maxTextSize>>20) //nolint:mnd // MB shift
	}

	switch k {
	case kindExcalidraw:
		return centered(`<div id="out">Rendering...</div>`) + jsonData(string(data)) + excalidrawScript, nil
	case kindMermaid:
		return toggledVisual(`<pre class="mermaid">`+html.EscapeString(string(data))+`</pre>`+mermaidScript,
			highlight(name, string(data))), nil
	case kindSVG:
		return toggledVisual(`<img class="img" src="`+html.EscapeString(rawURL)+`" alt="`+html.EscapeString(name)+`">`,
			highlight(name, string(data))), nil
	case kindCSV, kindTSV:
		return toggled(csvTable(string(data), k == kindTSV), highlight(name, string(data))), nil
	case kindHTML:
		return toggled(sandboxFrame(string(data)), highlight(name, string(data))), nil
	case kindMarkdown:
		return toggled(
			`<iframe id="md" sandbox="allow-same-origin" class="frame" data-base="`+
				html.EscapeString(strings.Replace(rawURL, "/raw/", "/rel/", 1))+`/"></iframe>`+
				jsonData(string(data))+markdownScript,
			highlight(name, string(data)),
		), nil
	case kindDrawio:
		cfg, err := json.Marshal(map[string]any{
			"highlight": "#0000ff", "nav": true, "resize": true,
			"toolbar": "zoom layers lightbox", "xml": string(data),
		})
		if err != nil {
			return "", err
		}
		return centered(`<div class="mxgraph" data-mxgraph="`+html.EscapeString(string(cfg))+`"></div>`) +
			drawioScript, nil
	case kindJSON:
		raw := highlight(name, string(data))
		var pretty bytes.Buffer
		if err := json.Indent(&pretty, data, "", "  "); err != nil {
			return viewLabel("original (not valid JSON, cannot be re-formatted)") + raw, nil
		}
		return toggled(
			viewLabel("re-formatted (Tab: show original)")+highlight(name, pretty.String()),
			viewLabel("original (Tab: show re-formatted)")+raw), nil
	case kindImage, kindText, kindPDF:
	}

	nameJSON, _ := json.Marshal(name)
	return `<div id="src">` + highlight(name, string(data)) + `</div><div id="outline" hidden></div>` +
		`<script>const outlineName = ` + strings.ReplaceAll(string(nameJSON), "<", `\u003c`) + `;</script>` +
		outlineScript, nil
}

func highlight(name, src string) string {
	lexer := lexers.Match(name)
	if lexer == nil {
		lexer = lexers.Analyse(src)
	}
	if lexer == nil {
		lexer = lexers.Fallback
	}
	lexer = chroma.Coalesce(lexer)
	style := styles.Get("github-dark")
	if style == nil {
		style = styles.Fallback
	}
	formatter := chromahtml.New(chromahtml.WithLineNumbers(true), chromahtml.TabWidth(4)) //nolint:mnd // tab width
	it, err := lexer.Tokenise(nil, src)
	if err != nil {
		return "<pre>" + html.EscapeString(src) + "</pre>"
	}
	var sb strings.Builder
	if err := formatter.Format(&sb, style, it); err != nil {
		return "<pre>" + html.EscapeString(src) + "</pre>"
	}
	return `<div class="code">` + sb.String() + `</div>`
}

// sandboxFrame shows untrusted html without allowing scripts to run
func sandboxFrame(src string) string {
	return `<iframe sandbox="allow-same-origin" class="frame" srcdoc="` + html.EscapeString(src) + `"></iframe>`
}

// centered places visual content in the middle of the window
func centered(body string) string {
	return `<div class="center">` + body + `</div>`
}

func toggledVisual(rendered, source string) string {
	return toggled(centered(rendered), source)
}

// toggled builds a page that switches between a rendered view and the
// highlighted source with Tab, v or F3.
func toggled(rendered, source string) string {
	return `<div id="rendered">` + rendered + `</div><div id="source" hidden>` + source + `</div>` + toggleScript
}

// viewLabel tells which version of the content is shown
func viewLabel(text string) string {
	return `<div class="viewlabel">` + html.EscapeString(text) + `</div>`
}

// jsonData embeds raw text so that scripts can read it without escaping issues.
func jsonData(s string) string {
	b, _ := json.Marshal(s)
	safe := strings.ReplaceAll(string(b), "<", `\u003c`)
	return `<script type="application/json" id="data">` + safe + `</script>`
}

func page(title, body string) string {
	return `<!DOCTYPE html><html><head><meta charset="utf-8"><link rel="icon" type="image/png" sizes="256x256" href="/icon.png"><title>` + html.EscapeString(
		title,
	) + `</title>
<style>
body{margin:0;background:#0d1117;color:#c9d1d9;font-family:sans-serif}
header{position:sticky;top:0;z-index:10;flex:none;padding:8px 16px;background:#161b22;border-bottom:1px solid #30363d;font-size:14px}
html{height:100%}
body{min-height:100%}
body{display:flex;flex-direction:column}
main{padding:16px;flex:1;display:flex;flex-direction:column}
main>div{flex:1}
.code pre{margin:0;padding:12px;border-radius:6px;overflow:auto;font-size:13px;line-height:1.45}
body.has-map main{padding-right:130px}
body.has-imgs main{padding-left:156px}
#imgs{position:fixed;left:0;top:34px;bottom:0;width:140px;overflow-y:auto;background:#0d1117;border-right:1px solid #30363d;padding:6px;box-sizing:border-box;z-index:5}
#imgs .th{margin-bottom:6px;padding:3px;border-radius:4px;cursor:pointer;border:2px solid transparent}
#imgs .th.cur{border-color:#58a6ff;background:#1f6feb44}
#imgs .th.sel{background:#23863655;border-color:#2ea043}
#imgs .th.sel.cur{border-color:#58a6ff}
#imgs .th.sel span{color:#7ee787}
#imgs .th img{display:block;width:100%;height:80px;object-fit:contain;background:#161b22}
#imgs .th span{display:block;font-size:11px;color:#8b949e;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
#imgs .none{color:#8b949e;font-size:12px}
#minimap{position:fixed;right:0;bottom:0;width:110px;overflow:hidden;background:#0d1117;border-left:1px solid #30363d;cursor:pointer}
.mm-inner{position:absolute;left:0;top:0;transform-origin:0 0;pointer-events:none;opacity:.55}
.mm-inner .code pre{overflow:hidden;padding:0}
.mm-view{position:absolute;left:0;right:0;background:#ffffff22;pointer-events:none}
.img{max-width:100%;max-height:calc(100vh - 80px);display:block;margin:0 auto;background:#fff}
.mermaid,#out{background:#fff;color:#000;padding:16px;border-radius:6px;overflow:auto}
.mxgraph{background:#fff;border-radius:6px;width:100%}
.center>.mxgraph{margin:auto!important}
#pdf{display:flex;flex-direction:column;align-items:center;gap:12px;color:#8b949e}
#pdf .pg{background:#fff;box-shadow:0 1px 4px #0008;overflow:hidden}
#pdf.map{margin-right:148px}
#pagemap{position:fixed;right:0;top:0;bottom:0;width:136px;overflow-y:auto;background:#0d1117;border-left:1px solid #30363d;padding:8px;box-sizing:border-box;display:flex;flex-direction:column;align-items:center;gap:8px;z-index:5}
#pagemap .th{background:#fff;overflow:hidden;cursor:pointer;flex:none;position:relative;outline:2px solid transparent}
#pagemap .th.cur{outline-color:#58a6ff}
#pagemap .th i{position:absolute;right:2px;bottom:2px;font:10px sans-serif;color:#fff;background:#000a;padding:0 3px;border-radius:2px}
.frame{width:100%;height:calc(100vh - 80px);border:0;background:#fff;border-radius:6px}
.center{display:flex;height:100%;min-height:calc(100vh - 80px)}
.center>*{margin:auto}
#editors{position:fixed;inset:0;background:#0008;display:flex;align-items:center;justify-content:center}
#editors>div{background:#161b22;border:1px solid #30363d;border-radius:6px;padding:16px;min-width:240px}
#editors button{display:block;width:100%;margin:6px 0;padding:6px;background:#21262d;color:#c9d1d9;border:1px solid #30363d;border-radius:4px;cursor:pointer;text-align:left}
#help{position:fixed;inset:0;background:#0008;display:flex;align-items:center;justify-content:center}
#help>div{background:#161b22;border:1px solid #30363d;border-radius:6px;padding:16px}
#help td{padding:2px 12px 2px 0;font-size:13px}
#help td:first-child{font-family:monospace;color:#58a6ff}
#editors button:focus{outline:2px solid #58a6ff}
[hidden]{display:none!important}
#search{position:fixed;bottom:0;left:0;right:0;padding:8px;background:#161b22;border-top:1px solid #30363d}
#search input{width:100%;box-sizing:border-box;padding:6px;background:#0d1117;color:#c9d1d9;border:1px solid #30363d;border-radius:4px}
.err{color:#f85149}
.viewlabel{display:none}
#outline{font:14px/1.6 monospace;max-width:900px}
#outline .hint,#outline .none{color:#8b949e;margin-bottom:8px;font-family:sans-serif;font-size:13px}
#outline .it{padding:1px 8px;border-radius:4px;cursor:pointer;white-space:pre;overflow:hidden;text-overflow:ellipsis}
#outline .it.sel{background:#1f6feb44;outline:1px solid #58a6ff}
#outline .kind{display:inline-block;width:3.2em;font-size:11px;color:#8b949e}
#outline .kind.class{color:#d2a8ff}#outline .kind.func{color:#7ee787}
#hex{margin:0;font:13px/1.45 monospace;white-space:pre}
#hex .off,.hexinfo{color:#6e7681}
#hex .b0{color:#6e7681}
#hex .bp{color:#7ee787}
#hex .bw{color:#79c0ff}
#hex .bc{color:#ff7b72}
#hex .bh{color:#ffa657}
</style></head><body><header>` + html.EscapeString(
		title,
	) + ` <span style="float:right;color:#8b949e">q / Esc to close</span></header><main>` + body + `</main>` + helpScript + closeScript + minimapScript + `</body></html>`
}

// editorUI renders the editor picker and the E / F4 handler
func editorUI(token string, editors []Choice) string {
	return editorPicker(token, editors) + imagesScript(token) + mapsScript(token) + keysScript(token)
}

func editorPicker(token string, editors []Choice) string {
	if len(editors) == 0 {
		return defaultEditScript(token)
	}
	names := make([]string, len(editors))
	for i, e := range editors {
		names[i] = e.Name
	}
	list, _ := json.Marshal(names)
	return `<div id="editors" hidden><div><strong>Open with</strong></div></div>` +
		`<script>
(() => {
  const editors = ` + string(list) + `;
  const dlg = document.getElementById('editors');
  const launch = i => {
    fetch('/edit/` + token + `?i=' + i, {method: 'POST'}).then(r => {
      if (!r.ok) r.text().then(t => alert(t));
      else window.close();
    });
    dlg.hidden = true;
  };
  const box = dlg.firstChild;
  let sel = 0;
  const select = i => {
    sel = (i + editors.length) % editors.length;
    box.querySelectorAll('button')[sel].focus();
  };
  editors.forEach((name, i) => {
    const b = document.createElement('button');
    b.textContent = (i + 1) + '. ' + name;
    b.onclick = () => launch(i);
    box.appendChild(b);
  });
  addEventListener('keydown', e => {
    if (e.target instanceof HTMLInputElement) return;
    if (!dlg.hidden) {
      e.stopImmediatePropagation();
      e.preventDefault();
      if (e.key === 'Escape') dlg.hidden = true;
      else if (e.key === 'ArrowDown' || e.key === 'j') select(sel + 1);
      else if (e.key === 'ArrowUp' || e.key === 'k') select(sel - 1);
      else if (e.key === 'Enter') launch(sel);
      else if (/^[1-9]$/.test(e.key) && editors[+e.key - 1]) launch(+e.key - 1);
      return;
    }
    if (e.key !== 'E' && e.key !== 'F4') return;
    e.preventDefault();
    if (editors.length === 1) launch(0);
    else { dlg.hidden = false; select(0); }
  }, true);
})();
</script>` + defaultEditScript(token)
}

// keysScript handles the keys that move between files and scroll pages. Up, Down, j and k go to the previous
// or next file, or image when the image column is shown, Ctrl makes the steps bigger. Home and End go to the
// first or last one. PageUp and PageDown scroll by half a page.
func keysScript(token string) string {
	return `<script>
(() => {
  const BIG = 10;
  window.spfScrollTarget = () => {
    const f = [...document.querySelectorAll('iframe.frame')].find(x => x.offsetParent !== null);
    return f && f.contentWindow ? f.contentWindow : window;
  };
  const step = d => {
    if (window.spfImageStep && window.spfImageStep(d)) return;
    fetch('/nav/` + token + `?d=' + d, {method: 'POST'}).then(r => r.ok ? r.text() : null).then(u => { if (u) location.replace(u); });
  };
  addEventListener('keydown', e => {
    if (e.target instanceof HTMLInputElement || e.metaKey || e.altKey || e.shiftKey) return;
    const o = document.getElementById('outline');
    if (o && !o.hidden) return;
    const dir = {ArrowUp: -1, k: -1, ArrowDown: 1, j: 1}[e.key];
    if (dir !== undefined) step(dir * (e.ctrlKey ? BIG : 1));
    else if (e.key === 'Home' && !e.ctrlKey) step(-1e9);
    else if (e.key === 'End' && !e.ctrlKey) step(1e9);
    else if ((e.key === 'PageUp' || e.key === 'PageDown') && !e.ctrlKey) {
      const w = window.spfScrollTarget();
      w.scrollBy(0, (e.key === 'PageUp' ? -1 : 1) * 0.5 * w.innerHeight);
    } else return;
    e.preventDefault();
  });
})();
</script>`
}

// defaultEditScript opens the file with the default editor of the app on e, and closes the window
func defaultEditScript(token string) string {
	return `<script>
addEventListener('keydown', e => {
  if (e.target instanceof HTMLInputElement || e.key !== 'e' || e.ctrlKey || e.metaKey || e.altKey) return;
  if (document.getElementById('editors') && !document.getElementById('editors').hidden) return;
  e.preventDefault();
  fetch('/default-edit/` + token + `', {method: 'POST'}).then(r => {
    if (r.ok) window.close();
    else r.text().then(t => alert(t));
  });
});
const badge = document.createElement('span');
badge.style.cssText = 'margin-left:16px;padding:1px 8px;border-radius:10px;font-size:12px';
badge.hidden = true;
document.querySelector('header').firstChild.after(badge);
const ver = document.createElement('span');
ver.style.cssText = 'margin-left:8px;padding:1px 8px;border-radius:10px;font-size:12px;font-weight:bold;color:#fff';
ver.hidden = true;
badge.after(ver);
const syncVer = () => {
  const l = [...document.querySelectorAll('.viewlabel')].find(x => !x.closest('[hidden]'));
  ver.hidden = !l;
  if (!l) return;
  const re = l.textContent.startsWith('re-formatted');
  ver.textContent = re ? 're-formatted' : 'original';
  ver.style.background = re ? '#1f6feb' : '#9a6700';
};
syncVer();
addEventListener('viewchange', syncVer);
const sync = toggle => fetch('/select/` + token + `?toggle=' + toggle, {method: 'POST'}).then(r => r.ok ? r.text() : null).then(t => {
  if (t === null) return;
  badge.hidden = false;
  badge.textContent = t === '1' ? 'selected' : 'not selected';
  badge.style.background = t === '1' ? '#238636' : '#21262d';
  badge.style.color = t === '1' ? '#fff' : '#8b949e';
  dispatchEvent(new Event('spf-selection'));
});
sync(0);
addEventListener('focus', () => sync(0));
addEventListener('keydown', e => {
  if (e.target instanceof HTMLInputElement || e.key !== ' ' || e.ctrlKey || e.metaKey || e.altKey || e.shiftKey) return;
  e.preventDefault();
  sync(1);
});
const act = a => fetch('/action/` + token + `?a=' + a, {method: 'POST'}).then(r => { if (r.ok) window.close(); });
addEventListener('keydown', e => {
  if (e.target instanceof HTMLInputElement || e.metaKey || e.altKey) return;
  const m = /^Digit(\d)$/.exec(e.code);
  if (e.key === 'Delete' && !e.ctrlKey) {
    e.preventDefault();
    act(e.shiftKey ? 'delete-permanent' : 'delete');
  } else if (e.key === 'F5' || e.key === 'F6') {
    e.preventDefault();
    act((e.key === 'F5' ? 'copy' : 'move') + '-next');
  } else if (m && e.shiftKey && !e.ctrlKey) {
    e.preventDefault();
    transferDialog(m[1]);
  }
});
let dlg = null;
const transferDialog = n => {
  if (dlg) dlg.remove();
  dlg = document.createElement('div');
  dlg.style.cssText = 'position:fixed;inset:0;display:flex;align-items:center;justify-content:center;background:rgba(0,0,0,.5);z-index:99999';
  dlg.innerHTML = '<div style="background:#161b22;color:#c9d1d9;border:1px solid #30363d;border-radius:8px;padding:20px 28px;font:16px sans-serif;text-align:center">' +
    'Transfer to panel ' + n + '<br><br><strong>[c]</strong> copy &nbsp; <strong>[m]</strong> move &nbsp; <strong>[q/esc]</strong> cancel</div>';
  document.body.appendChild(dlg);
  const onKey = e => {
    if (e.ctrlKey || e.metaKey || e.altKey) return;
    e.preventDefault();
    e.stopImmediatePropagation();
    const k = e.key.toLowerCase();
    if (k !== 'c' && k !== 'm' && k !== 'q' && k !== 'escape') return;
    removeEventListener('keydown', onKey, true);
    dlg.remove();
    dlg = null;
    if (k === 'c' || k === 'm') fetch('/action/` + token + `?a=' + (k === 'c' ? 'do-copy:' : 'do-move:') + n, {method: 'POST'});
  };
  addEventListener('keydown', onKey, true);
};
</script>`
}

// minimapScript shows a scaled-down overview of highlighted code. Text is replaced
// with blocks so that it does not take part in searching.
const minimapScript = `<script>
(() => {
  const K = 0.12, W = 110, MAX_CHARS = 400000;
  const map = document.createElement('div');
  map.id = 'minimap';
  map.hidden = true;
  const inner = document.createElement('div');
  inner.className = 'mm-inner';
  const view = document.createElement('div');
  view.className = 'mm-view';
  map.append(inner, view);
  document.body.appendChild(map);
  let offset = 0, top0 = 0;
  const code = () => [...document.querySelectorAll('.code')].find(x => !map.contains(x) && x.offsetParent !== null);
  const update = () => {
    const clone = inner.firstChild;
    if (map.hidden || !clone) return;
    map.style.top = document.querySelector('header').offsetHeight + 'px';
    const src = code();
    top0 = src.getBoundingClientRect().top + scrollY;
    const maxScroll = Math.max(1, document.documentElement.scrollHeight - innerHeight);
    const scaledH = clone.offsetHeight * K, mapH = map.clientHeight;
    offset = scaledH > mapH ? Math.min(1, scrollY / maxScroll) * (scaledH - mapH) : 0;
    inner.style.transform = 'translateY(' + (-offset) + 'px) scale(' + K + ')';
    view.style.top = ((scrollY - top0) * K - offset) + 'px';
    view.style.height = innerHeight * K + 'px';
  };
  const build = () => {
    const src = code();
    map.hidden = !src || src.textContent.length > MAX_CHARS;
    document.body.classList.toggle('has-map', !map.hidden);
    if (map.hidden) return;
    const clone = src.cloneNode(true);
    clone.style.width = (W / K) + 'px';
    const walker = document.createTreeWalker(clone, NodeFilter.SHOW_TEXT);
    for (let n = walker.nextNode(); n; n = walker.nextNode()) n.nodeValue = n.nodeValue.replace(/\S/g, '\u2588');
    inner.replaceChildren(clone);
    update();
  };
  const jump = e => {
    const y = e.clientY - map.getBoundingClientRect().top;
    scrollTo(0, (y + offset) / K + top0 - innerHeight / 2);
  };
  let dragging = false;
  map.addEventListener('mousedown', e => { dragging = true; jump(e); e.preventDefault(); });
  addEventListener('mousemove', e => { if (dragging) jump(e); });
  addEventListener('mouseup', () => { dragging = false; });
  addEventListener('scroll', update);
  addEventListener('resize', update);
  addEventListener('viewchange', build);
  build();
})();
</script>`

const helpScript = `<div id="help" hidden><div><strong>Keys</strong><table>
<tr><td>Up / Down / j / k</td><td>previous / next file, or image when the thumbnail column is shown</td></tr>
<tr><td>Ctrl+Up / Down / j / k</td><td>go 10 files (images) at once</td></tr>
<tr><td>Home / End</td><td>first / last file (image)</td></tr>
<tr><td>PageUp / PageDown</td><td>scroll by half a page, previous / next page of rows of an SQLite table</td></tr>
<tr><td>Shift+arrows / H J K L</td><td>scroll, also a zoomed image</td></tr>
<tr><td>Tab</td><td>on an image: show or hide the column of image thumbnails; otherwise switch to the other view</td></tr>
<tr><td>Delete, Shift+Delete</td><td>move to trash, delete permanently (asks in the file manager)</td></tr>
<tr><td>Space</td><td>select or unselect the file</td></tr>
<tr><td>e / Ctrl+e</td><td>close and edit in the default editor</td></tr>
<tr><td>E / F4</td><td>open with an editor</td></tr>
<tr><td>g / m</td><td>image: show its GPS location in Google Maps / mapy.com</td></tr>
<tr><td>F5 / F6</td><td>copy / move to the next panel</td></tr>
<tr><td>Ctrl+N / Shift+N</td><td>copy / move to panel N (0-9)</td></tr>
<tr><td>Tab / v / F3</td><td>switch rendered and source view</td></tr>
<tr><td>n</td><td>Markdown: break lines at line ends or not</td></tr>
<tr><td>m</td><td>Markdown: monospaced or regular font</td></tr>
<tr><td>/</td><td>search</td></tr>
<tr><td>+ / - / f / r</td><td>zoom in / out / fit / reset</td></tr>
<tr><td>?</td><td>show or hide this help</td></tr>
<tr><td>q / Esc</td><td>close the window</td></tr>
</table></div></div>
<script>
(() => {
  const help = document.getElementById('help');
  addEventListener('keydown', e => {
    if (e.target instanceof HTMLInputElement) return;
    if (e.key === '?') {
      e.preventDefault();
      e.stopImmediatePropagation();
      help.hidden = !help.hidden;
    } else if (!help.hidden && (e.key === 'Escape' || e.key === 'q')) {
      e.preventDefault();
      e.stopImmediatePropagation();
      help.hidden = true;
    }
  }, true);
})();
</script>`

const closeScript = `<div id="search" hidden><input placeholder="Search (Enter: next, Shift+Enter: previous, Esc: close)"></div>
<script>
(() => {
  const bar = document.getElementById('search');
  const input = bar.firstChild;
  const find = back => {
    if (!input.value) return;
    const frame = document.querySelector('iframe:not([hidden])');
    const visible = frame && frame.offsetParent !== null;
    const w = visible ? frame.contentWindow : window;
    if (!w.find(input.value, false, back, true)) input.style.outline = '2px solid #f85149';
    else input.style.outline = '';
  };
  // f fits visual content to the window, r restores its original size
  const visual = () => [...document.querySelectorAll('.center > *')].find(x => x.offsetParent !== null);
  const zoomBy = factor => {
    const el = visual();
    if (!el) return;
    el.style.maxWidth = 'none';
    el.style.maxHeight = 'none';
    el.style.zoom = Math.min(20, Math.max(0.05, (parseFloat(el.style.zoom) || 1) * factor));
    upgrade(el);
  };
  // A thumbnail is replaced by the original image when it would have to be enlarged, and back when it is not
  // needed anymore. The zoom is adjusted so that the size on the screen stays the same.
  const upgrade = el => {
    if (!el.dataset || !el.dataset.full) return;
    const zoom = parseFloat(el.style.zoom) || 1;
    if (el.dataset.mode !== 'full') {
      if (zoom <= 1 || el.dataset.loading) return;
      el.dataset.loading = '1';
      const probe = new Image();
      probe.onload = () => {
        delete el.dataset.loading;
        const z = parseFloat(el.style.zoom) || 1;
        if (z <= 1 || !probe.naturalWidth) return;
        const ratio = el.naturalWidth / probe.naturalWidth;
        el.dataset.ratio = ratio;
        el.dataset.mode = 'full';
        el.style.zoom = z * ratio;
        el.src = el.dataset.full;
      };
      probe.onerror = () => { delete el.dataset.loading; };
      probe.src = el.dataset.full;
    } else if (zoom <= +el.dataset.ratio) {
      el.dataset.mode = 'thumb';
      el.style.zoom = zoom / +el.dataset.ratio;
      el.src = el.dataset.thumb;
    }
  };
  const SCROLL = 80;
  const scrollKeys = {
    ArrowUp: [0, -1], K: [0, -1], ArrowDown: [0, 1], J: [0, 1],
    ArrowLeft: [-1, 0], H: [-1, 0], ArrowRight: [1, 0], L: [1, 0],
  };
  const zoomContent = fit => {
    const el = visual();
    if (!el) return;
    el.style.maxWidth = 'none';
    el.style.maxHeight = 'none';
    el.style.zoom = 1;
    if (!fit) return;
    const r = el.getBoundingClientRect();
    const aw = innerWidth - 40, ah = innerHeight - document.querySelector('header').offsetHeight - 40;
    if (r.width > 0 && r.height > 0) el.style.zoom = Math.min(aw / r.width, ah / r.height);
    upgrade(el);
  };
  addEventListener('keydown', e => {
    if (e.target === input) {
      if (e.key === 'Escape') { bar.hidden = true; input.blur(); }
      else if (e.key === 'Enter') find(e.shiftKey);
      return;
    }
    // Keep the browser's own find bar from popping up (Ctrl+F, F3, quick find, find as you type)
    const printable = e.key.length === 1 && !e.ctrlKey && !e.metaKey && !e.altKey;
    if (printable || e.key === 'F3') e.preventDefault();
    if (e.key === '/' || ((e.ctrlKey || e.metaKey) && e.key === 'f')) {
      e.preventDefault();
      bar.hidden = false;
      input.focus();
      input.select();
      return;
    }
    if (e.key === '+' || e.key === '=') { zoomBy(1.25); return; }
    if (e.key === '-' || e.key === '_') { zoomBy(0.8); return; }
    if (e.shiftKey && scrollKeys[e.key]) {
      e.preventDefault();
      const [dx, dy] = scrollKeys[e.key];
      (window.spfScrollTarget ? window.spfScrollTarget() : window).scrollBy(dx * SCROLL, dy * SCROLL);
      return;
    }
    if (e.key === 'f' || e.key === 'r') { zoomContent(e.key === 'f'); return; }
    if (e.key === 'q' || e.key === 'Escape') window.close();
  });
})();
</script>`

const toggleScript = `<script>
addEventListener('keydown', e => {
  if (e.target instanceof HTMLInputElement) return;
  if (e.key !== 'Tab' && e.key !== 'v' && e.key !== 'F3') return;
  const r = document.getElementById('rendered'), s = document.getElementById('source');
  if (!r || !s) return;
  e.preventDefault();
  r.hidden = !r.hidden;
  s.hidden = !s.hidden;
  dispatchEvent(new Event('viewchange'));
});
</script>`

const markdownScript = `<script type="module">
const frame = document.getElementById('md');
const text = JSON.parse(document.getElementById('data').textContent);
let breaks = true;
let mono = false;
const render = async () => {
  try {
    const { marked } = await import('https://cdn.jsdelivr.net/npm/marked@12/lib/marked.esm.js');
    const css = 'body{font-family:' + (mono ? 'monospace' : 'sans-serif') + ';max-width:860px;margin:16px auto;padding:0 16px;line-height:1.5}' +
      'pre,code{background:#f3f3f3}pre{padding:8px;overflow:auto}img{max-width:100%}' +
      'table{border-collapse:collapse}td,th{border:1px solid #ccc;padding:4px 8px}';
    const y = frame.contentWindow ? frame.contentWindow.scrollY : 0;
    const base = '<base href="' + location.origin + frame.dataset.base + '">';
    frame.srcdoc = base + '<style>' + css + '</style>' + marked.parse(text, { breaks });
    frame.onload = () => {
      frame.contentWindow.scrollTo(0, y);
      frame.contentWindow.addEventListener('keydown', onKey);
      // Keys typed while the frame has the focus are handled by the page too
      frame.contentWindow.addEventListener('keydown', ev => {
        const c = new KeyboardEvent('keydown', {key: ev.key, code: ev.code, ctrlKey: ev.ctrlKey, shiftKey: ev.shiftKey, altKey: ev.altKey, metaKey: ev.metaKey, cancelable: true});
        dispatchEvent(c);
        if (c.defaultPrevented) ev.preventDefault();
      });
    };
  } catch (e) {
    frame.srcdoc = '<pre>Cannot render Markdown: ' + String(e).replace(/</g, '&lt;') + '</pre>';
  }
};
const onKey = e => {
  if (!e.isTrusted || e.target instanceof HTMLInputElement || e.ctrlKey || e.metaKey || e.altKey) return;
  if (e.key !== 'n' && e.key !== 'm') return;
  e.preventDefault();
  if (e.key === 'n') breaks = !breaks; else mono = !mono;
  render();
};
addEventListener('keydown', onKey);
render();
</script>`

const mermaidScript = `<script type="module">
import mermaid from 'https://cdn.jsdelivr.net/npm/mermaid@11/dist/mermaid.esm.min.mjs';
mermaid.initialize({startOnLoad: true});
</script>`

const drawioScript = `<script src="https://viewer.diagrams.net/js/viewer-static.min.js"></script>`

const excalidrawScript = `<script type="module">
const out = document.getElementById('out');
try {
  const mod = await import('https://esm.sh/@excalidraw/excalidraw@0.17.6?deps=react@18.2.0,react-dom@18.2.0');
  const exportToSvg = mod.exportToSvg || (mod.default && mod.default.exportToSvg);
  if (!exportToSvg) throw new Error('exportToSvg not found in ' + Object.keys(mod).join(','));
  const scene = JSON.parse(JSON.parse(document.getElementById('data').textContent));
  const svg = await exportToSvg({
    elements: scene.elements || [],
    appState: { ...(scene.appState || {}), exportBackground: true, viewBackgroundColor: '#ffffff' },
    files: scene.files || {},
  });
  svg.style.maxWidth = '100%';
  svg.style.height = 'auto';
  out.replaceChildren(svg);
} catch (e) {
  out.textContent = 'Cannot render Excalidraw file: ' + e;
}
</script>`

// launch opens url in its own app-style window (no tabs or toolbars) when a Chromium based browser is
// available, falling back to the system default opener.
func launch(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		for _, b := range []string{"google-chrome", "google-chrome-stable", "chrome", "chromium", "chromium-browser"} {
			if p, err := exec.LookPath(b); err == nil {
				cmd = exec.Command(p, append(linuxWindowArgs(p), "--app="+url)...)
				break
			}
		}
		if cmd == nil {
			cmd = exec.Command("xdg-open", url)
		}
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("cannot open viewer: %w", err)
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

const (
	windowClass = "spf-viewer"
	desktopFile = "[Desktop Entry]\nType=Application\nName=Superfile Viewer\nIcon=" + windowClass +
		"\nStartupWMClass=" + windowClass + "\nNoDisplay=true\nExec=spf\n"
)

// linuxWindowArgs gives the viewer window its own WM_CLASS, backed by a desktop entry and a 256px icon, so
// that the window switcher (Alt+Tab) shows a sharp icon. Chromium only reuses the class with its own profile,
// otherwise the window joins the already running browser. Setup errors only cost the icon.
func linuxWindowArgs(browser string) []string {
	args := []string{"--class=" + windowClass, "--no-first-run"}
	home, err := os.UserHomeDir()
	if err != nil {
		return args
	}
	// A snap browser cannot write to ~/.cache, a separate profile there would silently fall back to the
	// running browser session and ignore the class.
	profile := filepath.Join(home, ".cache", "superfile", "viewer-profile")
	if strings.HasPrefix(browser, "/snap/") || strings.Contains(browser, "/snap/bin/") {
		profile = filepath.Join(home, "snap", "chromium", "common", "spf-viewer-profile")
	}
	args = append(args, "--user-data-dir="+profile)
	share := filepath.Join(home, ".local", "share")
	iconDir := filepath.Join(share, "icons", "hicolor", "256x256", "apps")
	appDir := filepath.Join(share, "applications")
	if os.MkdirAll(iconDir, 0o750) == nil && os.MkdirAll(appDir, 0o750) == nil {
		iconPath := filepath.Join(iconDir, windowClass+".png")
		if cur, rerr := os.ReadFile(iconPath); rerr != nil || !bytes.Equal(cur, iconPNG) {
			_ = os.WriteFile(iconPath, iconPNG, 0o600)
			// A stale icon-theme.cache hides the new icon (blank in Alt+Tab).
			_ = exec.Command("gtk-update-icon-cache", "-f", "-t", //nolint:gosec // fixed args
				filepath.Join(share, "icons", "hicolor")).Run()
		}
		_ = os.WriteFile(filepath.Join(appDir, windowClass+".desktop"), []byte(desktopFile), 0o600)
	}
	return args
}

// outlineScript lists classes, methods and functions of source code with simple per-language patterns.
// Tab switches between the code and the outline, and choosing an item jumps to it in the code.
const outlineScript = `<script>
(() => {
  const NAME = '(\\w+)';
  const MODS = '(?:(?:public|private|protected|internal|static|final|abstract|virtual|override|async|inline|extern|synchronized|unsafe|const|constexpr|open|sealed|data|partial|export|default|pub(?:\\([^)]*\\))?)\\s+)*';
  const classRe = new RegExp('^\\s*' + MODS + '(class|interface|enum|record|struct|object|trait|protocol|extension|namespace|union|module)\\s+' + NAME);
  const cLike = new RegExp('^\\s*' + MODS + '[\\w:<>\\[\\],*&.?]+\\s+[*&]*(\\w+(?:::~?\\w+)?)\\s*\\([^;]*$');
  const notFunc = /^(return|new|else|if|while|for|switch|throw|delete|case|using|catch|do|sizeof|typeof|await|yield|goto)$/;
  const arrow = /^\s*(?:export\s+)?(?:const|let|var)\s+(\w+)\s*=\s*(?:async\s*)?(?:\([^)]*\)|\w+)\s*(?::[^=]+)?=>/;
  const jsMethod = /^\s+(?:(?:public|private|protected|static|async|readonly|get|set|override)\s+)*(\w+)\s*\([^)]*\)\s*(?::\s*[^={]+)?\{\s*$/;
  const langs = {
    go: [[/^func\s+(?:\(\s*\w*\s*\*?(\w+)[^)]*\)\s*)?(\w+)/, 'func', m => m[1] ? m[1] + '.' + m[2] : m[2]],
         [/^type\s+(\w+)\s+(?:struct|interface)/, 'class']],
    py: [[/^\s*class\s+(\w+)/, 'class'], [/^\s*(?:async\s+)?def\s+(\w+)/, 'func']],
    js: [[/^\s*(?:export\s+)?(?:default\s+)?(?:abstract\s+)?class\s+(\w+)/, 'class'],
         [/^\s*(?:export\s+)?(?:interface|enum|type|namespace)\s+(\w+)/, 'class'],
         [/^\s*(?:export\s+)?(?:default\s+)?(?:async\s+)?function\*?\s*(\w+)/, 'func'],
         [arrow, 'func'], [jsMethod, 'func', m => notFunc.test(m[1]) ? null : m[1]]],
    java: [[classRe, 'class', m => m[2]],
           [/^\s*(?:[\w]+\s+)*(?:fun|func|def)\s+(?:<[^>]*>\s*)?(?:[\w.]+\.)?(\w+)/, 'func'],
           [cLike, 'func', m => notFunc.test(m[1]) ? null : m[1]]],
    rs: [[/^\s*(?:pub(?:\([^)]*\))?\s+)?(?:const\s+)?(?:async\s+)?(?:unsafe\s+)?fn\s+(\w+)/, 'func'],
         [/^\s*(?:pub(?:\([^)]*\))?\s+)?(?:struct|enum|trait|mod|union)\s+(\w+)/, 'class'],
         [/^\s*(?:unsafe\s+)?impl\b([^{]*)/, 'class', m => 'impl' + m[1].replace(/\s+where\b.*/, '').trimEnd()]],
    rb: [[/^\s*(?:class|module)\s+([\w:]+)/, 'class'], [/^\s*def\s+(?:self\.)?([\w?!=]+)/, 'func']],
    php: [[/^\s*(?:abstract\s+|final\s+)?(?:class|interface|trait|enum)\s+(\w+)/, 'class'],
          [/^\s*(?:(?:public|private|protected|static|abstract|final)\s+)*function\s+&?(\w+)/, 'func']],
    lua: [[/^\s*(?:local\s+)?function\s+([\w.:]+)/, 'func']],
    sh: [[/^\s*function\s+(\w[\w-]*)/, 'func'], [/^\s*(\w[\w-]*)\s*\(\)\s*\{?/, 'func']],
    pl: [[/^\s*package\s+([\w:]+)/, 'class'], [/^\s*sub\s+(\w+)/, 'func']],
    ex: [[/^\s*defmodule\s+([\w.]+)/, 'class'], [/^\s*defp?\s+(\w+[?!]?)/, 'func']],
  };
  const exts = {
    go: 'go', py: 'py', pyi: 'py', js: 'js', jsx: 'js', mjs: 'js', cjs: 'js', ts: 'js', tsx: 'js', mts: 'js', cts: 'js',
    java: 'java', cs: 'java', kt: 'java', kts: 'java', scala: 'java', swift: 'java', c: 'java', h: 'java', cc: 'java',
    cpp: 'java', cxx: 'java', hpp: 'java', hh: 'java', m: 'java', mm: 'java', dart: 'java', groovy: 'java', zig: 'java',
    rs: 'rs', rb: 'rb', php: 'php', lua: 'lua', sh: 'sh', bash: 'sh', zsh: 'sh', pl: 'pl', pm: 'pl', ex: 'ex', exs: 'ex',
  };
  const rules = langs[exts[outlineName.split('.').pop().toLowerCase()]];
  const src = document.getElementById('src'), box = document.getElementById('outline');
  if (!rules || !src) return;
  const codeLines = () => src.querySelectorAll('pre > code > span');

  const lines = [...codeLines()].map(l => l.lastElementChild.textContent.replace(/\n$/, ''));
  const items = [];
  const stack = [];
  lines.forEach((text, i) => {
    const t = text.trim();
    if (!t || /^(\/\/|\/\*|\*|#|--)/.test(t) && !/^#\[/.test(t)) return;
    for (const [re, kind, fmt] of rules) {
      const m = re.exec(text);
      if (!m) continue;
      const name = fmt ? fmt(m) : m[1];
      if (!name) continue;
      const indent = text.length - text.trimStart().length;
      while (stack.length && stack[stack.length - 1] >= indent) stack.pop();
      items.push({line: i, kind, name, level: stack.length});
      stack.push(indent);
      break;
    }
  });

  let cur = 0;
  const rows = [];
  const hint = document.createElement('div');
  hint.className = 'hint';
  hint.textContent = 'Outline: Up/Down or j/k to choose, Enter or click to jump, Tab to go back to the code';
  box.append(hint);
  if (!items.length) {
    const none = document.createElement('div');
    none.className = 'none';
    none.textContent = 'No classes, methods or functions found';
    box.append(none);
  }
  items.forEach((it, i) => {
    const row = document.createElement('div');
    row.className = 'it';
    row.style.paddingLeft = (8 + it.level * 20) + 'px';
    const kind = document.createElement('span');
    kind.className = 'kind ' + it.kind;
    kind.textContent = it.kind;
    row.append(kind, it.name);
    row.addEventListener('click', () => jump(i));
    rows.push(row);
    box.append(row);
  });

  const open = () => !box.hidden;
  const select = i => {
    if (!rows.length) return;
    rows[cur].classList.remove('sel');
    cur = Math.max(0, Math.min(rows.length - 1, i));
    rows[cur].classList.add('sel');
    rows[cur].scrollIntoView({block: 'nearest'});
  };
  const show = outline => {
    box.hidden = !outline;
    src.hidden = outline;
    dispatchEvent(new Event('viewchange'));
  };
  const jump = i => {
    show(false);
    const el = codeLines()[items[i].line];
    if (!el) return;
    el.scrollIntoView({block: 'center'});
    el.style.background = '#bb800966';
    setTimeout(() => { el.style.background = ''; }, 1500);
  };

  addEventListener('keydown', e => {
    if (e.target instanceof HTMLInputElement || e.ctrlKey || e.metaKey || e.altKey) return;
    if (e.key === 'Tab') {
      e.preventDefault();
      e.stopImmediatePropagation();
      if (open()) show(false);
      else { show(true); select(cur); }
      return;
    }
    if (!open()) return;
    const move = {ArrowUp: -1, k: -1, ArrowDown: 1, j: 1, PageUp: -10, PageDown: 10}[e.key];
    if (move !== undefined) select(cur + move);
    else if (e.key === 'Home') select(0);
    else if (e.key === 'End') select(rows.length - 1);
    else if (e.key === 'Enter') { if (items.length) jump(cur); }
    else return;
    e.preventDefault();
    e.stopImmediatePropagation();
  });
  select(0);
})();
</script>`

// pdfScript renders the pages of a PDF file with pdf.js. Pages are drawn when they get close to the window.
// + and - change the zoom, f and r restore it. A minimap with all pages is shown on the right.
const pdfScript = `<script type="module">
const root = document.getElementById('pdf');
let scale = 1;
let gen = 0;
try {
  const base = 'https://cdn.jsdelivr.net/npm/pdfjs-dist@4.4.168/build/';
  const lib = await import(base + 'pdf.min.mjs');
  // A worker has to come from the same origin, so it is loaded as a blob
  const code = await (await fetch(base + 'pdf.worker.min.mjs')).text();
  lib.GlobalWorkerOptions.workerSrc = URL.createObjectURL(new Blob([code], {type: 'text/javascript'}));
  const doc = await lib.getDocument(root.dataset.src).promise;
  const first = (await doc.getPage(1)).getViewport({scale: 1});
  const build = () => {
    const id = ++gen;
    root.replaceChildren();
    const width = root.clientWidth * scale;
    const dpr = window.devicePixelRatio || 1;
    const watch = new IntersectionObserver(entries => entries.forEach(async en => {
      if (!en.isIntersecting) return;
      watch.unobserve(en.target);
      const page = await doc.getPage(+en.target.dataset.n);
      if (id !== gen) return;
      const w = page.getViewport({scale: 1});
      const vp = page.getViewport({scale: width / w.width * dpr});
      const c = document.createElement('canvas');
      c.width = vp.width;
      c.height = vp.height;
      c.style.width = vp.width / dpr + 'px';
      c.style.height = vp.height / dpr + 'px';
      await page.render({canvasContext: c.getContext('2d'), viewport: vp}).promise;
      if (id === gen) en.target.replaceChildren(c);
    }), {rootMargin: '1500px 0px'});
    for (let n = 1; n <= doc.numPages; n++) {
      const d = document.createElement('div');
      d.className = 'pg';
      d.dataset.n = n;
      d.style.width = width + 'px';
      d.style.height = width * first.height / first.width + 'px';
      root.append(d);
      watch.observe(d);
    }
  };
  const mini = document.createElement('div');
  mini.id = 'pagemap';
  document.body.append(mini);
  root.classList.add('map');
  const tw = 112;
  const th = tw * first.height / first.width;
  const thumbs = new IntersectionObserver(entries => entries.forEach(async en => {
    if (!en.isIntersecting) return;
    thumbs.unobserve(en.target);
    const page = await doc.getPage(+en.target.dataset.n);
    const w = page.getViewport({scale: 1});
    const vp = page.getViewport({scale: tw / w.width});
    const c = document.createElement('canvas');
    c.width = vp.width;
    c.height = vp.height;
    await page.render({canvasContext: c.getContext('2d'), viewport: vp}).promise;
    en.target.prepend(c);
  }), {root: mini, rootMargin: '600px 0px'});
  for (let n = 1; n <= doc.numPages; n++) {
    const d = document.createElement('div');
    d.className = 'th';
    d.dataset.n = n;
    d.style.width = tw + 'px';
    d.style.height = th + 'px';
    d.innerHTML = '<i>' + n + '</i>';
    d.onclick = () => root.children[n - 1] && root.children[n - 1].scrollIntoView();
    mini.append(d);
    thumbs.observe(d);
  }
  let curPage = 0;
  const mark = () => {
    let n = 1;
    const mid = innerHeight / 2;
    for (const pg of root.children) {
      if (pg.getBoundingClientRect().bottom > mid) { n = +pg.dataset.n; break; }
    }
    if (n === curPage) return;
    curPage = n;
    mini.querySelector('.cur')?.classList.remove('cur');
    const t = mini.children[n - 1];
    t.classList.add('cur');
    t.scrollIntoView({block: 'nearest'});
  };
  addEventListener('scroll', mark, {passive: true});
  build();
  mark();
  let timer = 0;
  addEventListener('resize', () => { clearTimeout(timer); timer = setTimeout(build, 200); });
  addEventListener('keydown', e => {
    if (e.target instanceof HTMLInputElement || e.ctrlKey || e.metaKey || e.altKey) return;
    const old = scale;
    if (e.key === '+' || e.key === '=') scale = Math.min(5, scale * 1.25);
    else if (e.key === '-' || e.key === '_') scale = Math.max(0.2, scale / 1.25);
    else if (e.key === 'f' || e.key === 'r') scale = 1;
    if (scale === old) return;
    const ratio = scrollY / Math.max(1, document.documentElement.scrollHeight);
    build();
    scrollTo(0, ratio * document.documentElement.scrollHeight);
  });
} catch (e) {
  root.textContent = 'Cannot render the PDF: ' + e;
}
</script>`
