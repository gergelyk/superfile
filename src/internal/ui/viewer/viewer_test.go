package viewer

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/yorukot/superfile/src/pkg/thumbs"
)

func write(t *testing.T, name, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	require.NoError(t, os.WriteFile(p, []byte(content), 0o600))
	return p
}

func TestRenderPage(t *testing.T) {
	tests := []struct {
		name, file, content, want string
		wantErr                   bool
	}{
		{"text", "a.go", "package main\nfunc <b>() {}", `class="code"`, false},
		{"image", "a.png", "x", `src="/raw/t"`, false},
		{"mermaid", "a.mmd", "graph TD; A-->B", `class="mermaid"`, false},
		{"drawio", "a.drawio", "<mxfile></mxfile>", "data-mxgraph", false},
		{"excalidraw", "a.excalidraw", `{"elements":[]}`, "exportToSvg", false},
		{"svg", "a.svg", "<svg></svg>", `id="source" hidden`, false},
		{"markdown", "a.md", "# hi", "marked", false},
		{"html", "a.html", "<p>hi</p>", `<iframe sandbox`, false},
		{"json", "a.json", `{"a":1}`, "    ", false},
		{"editors", "a.txt", "x", "/edit/t", false},
		{"pdf", "a.pdf", "%PDF-1.4\x00", `<div id="pdf" data-src="/raw/t"`, false},
		{"binary", "a.bin", "a\x00b", `<span class="off">00000000</span>`, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := RenderPage(write(t, tt.file, tt.content), "t", []Choice{{Name: "code"}})
			if tt.wantErr {
				require.ErrorIs(t, err, ErrNotViewable)
				return
			}
			require.NoError(t, err)
			assert.Contains(t, out, tt.want)
			if tt.name == "text" {
				assert.NotContains(t, out, "<b>")
			}
		})
	}
}

func TestServer(t *testing.T) {
	url, err := URL(write(t, "a.txt", "hello"), nil)
	require.NoError(t, err)
	resp, err := http.Get(url)
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	bad, err := http.Get(strings.Replace(url, "/v/", "/v/nope", 1))
	require.NoError(t, err)
	defer bad.Body.Close()
	assert.Equal(t, http.StatusNotFound, bad.StatusCode)
}

func TestDefaultEdit(t *testing.T) {
	got := make(chan string, 1)
	SetEditHandler(func(path string) { got <- path })
	t.Cleanup(func() { SetEditHandler(nil) })
	file := write(t, "b.txt", "hello")
	url, err := URL(file, nil)
	require.NoError(t, err)

	page, err := http.Get(url)
	require.NoError(t, err)
	defer page.Body.Close()
	body, err := io.ReadAll(page.Body)
	require.NoError(t, err)
	assert.Contains(t, string(body), "/default-edit/")

	resp, err := http.Post(strings.Replace(url, "/v/", "/default-edit/", 1), "text/plain", nil)
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, file, <-got)
}

func TestActionAndHelp(t *testing.T) {
	got := make(chan string, 1)
	SetActionHandler(func(a string) { got <- a })
	t.Cleanup(func() { SetActionHandler(nil) })
	url, err := URL(write(t, "c.txt", "hello"), nil)
	require.NoError(t, err)

	page, err := http.Get(url)
	require.NoError(t, err)
	defer page.Body.Close()
	body, err := io.ReadAll(page.Body)
	require.NoError(t, err)
	assert.Contains(t, string(body), `id="help"`)

	resp, err := http.Post(strings.Replace(url, "/v/", "/action/", 1)+"?a=move:3", "text/plain", nil)
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "move:3", <-got)
}

func TestNavAndSelect(t *testing.T) {
	selected := make(chan bool, 1)
	SetNavHandler(func(delta int) (string, error) { return "/v/next" + strings.Repeat("x", delta), nil })
	SetSelectHandler(func(toggle bool) bool { selected <- toggle; return toggle })
	t.Cleanup(func() { SetNavHandler(nil); SetSelectHandler(nil) })
	url, err := URL(write(t, "c.txt", "hello"), nil)
	require.NoError(t, err)

	resp, err := http.Post(strings.Replace(url, "/v/", "/nav/", 1)+"?d=1", "text/plain", nil)
	require.NoError(t, err)
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Equal(t, "/v/nextx", string(body))

	resp2, err := http.Post(strings.Replace(url, "/v/", "/select/", 1)+"?toggle=1", "text/plain", nil)
	require.NoError(t, err)
	defer resp2.Body.Close()
	assert.Equal(t, http.StatusOK, resp2.StatusCode)
	body2, err := io.ReadAll(resp2.Body)
	require.NoError(t, err)
	assert.Equal(t, "1", string(body2))
	assert.True(t, <-selected)
}

func TestOutlineOnlyForCode(t *testing.T) {
	code, err := RenderPage(write(t, "o.go", "package o\n\nfunc F() {}\n"), "tok", nil)
	require.NoError(t, err)
	assert.Contains(t, code, `id="outline"`)

	md, err := RenderPage(write(t, "o.md", "# hi\n"), "tok", nil)
	require.NoError(t, err)
	assert.NotContains(t, md, `id="outline"`)
}

func TestImageUsesThumbnail(t *testing.T) {
	dir := t.TempDir()
	orig := filepath.Join(dir, "p.png")
	require.NoError(t, os.WriteFile(orig, []byte("original"), 0o600))
	url, err := URL(orig, nil)
	require.NoError(t, err)
	get := func(u string) string {
		resp, err := http.Get(u)
		require.NoError(t, err)
		defer resp.Body.Close()
		b, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		return string(b)
	}
	raw := strings.Replace(url, "/v/", "/raw/", 1)
	assert.NotContains(t, get(url), "data-full")

	thumb := thumbs.Path(orig)
	require.NoError(t, os.MkdirAll(filepath.Dir(thumb), 0o755))
	require.NoError(t, os.WriteFile(thumb, []byte("thumb"), 0o600))
	assert.Contains(t, get(url), `?orig=1"`)
	assert.Equal(t, "thumb", get(raw))
	assert.Equal(t, "original", get(raw+"?orig=1"))
}

func TestJSONLabels(t *testing.T) {
	body, err := renderBody(write(t, "d.json", `{"a":1}`), "")
	require.NoError(t, err)
	assert.Contains(t, body, "re-formatted (Tab")
	assert.Contains(t, body, "original (Tab")

	body, err = renderBody(write(t, "bad.json", `{"a":`), "")
	require.NoError(t, err)
	assert.Contains(t, body, "not valid JSON")
}

func TestMapWithoutGPS(t *testing.T) {
	url, err := URL(write(t, "a.jpg", "not a real jpeg"), nil)
	require.NoError(t, err)
	resp, err := http.Post(strings.Replace(url, "/v/", "/map/", 1)+"?s=g", "text/plain", nil)
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)

	assert.Equal(t, "https://www.google.com/maps?q=50.5,14.25", MapURL("g", 50.5, 14.25))
	assert.Contains(t, MapURL("m", 50.5, 14.25), "mapy.com/en/zakladni?x=14.25&y=50.5")
}
