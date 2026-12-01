package viewer

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/rwcarlsen/goexif/exif"

	"github.com/yorukot/superfile/src/internal/remote"
	"github.com/yorukot/superfile/src/pkg/thumbs"
)

// ImageItem is an image of the directory that is listed in the image column of a viewer window
type ImageItem struct {
	Path    string
	Current bool
	// Selected is set for images that are selected in the file panel
	Selected bool
}

var (
	listHandler func() []ImageItem                //nolint:gochecknoglobals // shared app state
	gotoHandler func(path string) (string, error) //nolint:gochecknoglobals // shared app state
	// listed are the images that thumbnails may be served for
	davThumb func(path string) ([]byte, error) //nolint:gochecknoglobals // shared app state
	listed   = map[string]bool{}               //nolint:gochecknoglobals // shared app state
)

// IsImage tells whether the viewer shows the file as an image
func IsImage(path string) bool {
	return imageExts[strings.ToLower(filepath.Ext(path))]
}

func isJPEG(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext == ".jpg" || ext == ".jpeg"
}

// SetListHandler sets the function that returns the images of the directory of the file panel, and which
// of them is under the cursor.
func SetListHandler(fn func() []ImageItem) {
	mu.Lock()
	listHandler = fn
	mu.Unlock()
}

// SetRemoteThumbHandler sets the function that returns the embedded thumbnail of a JPEG on a WebDAV server
func SetRemoteThumbHandler(fn func(path string) ([]byte, error)) {
	mu.Lock()
	davThumb = fn
	mu.Unlock()
}

// SetGotoHandler sets the function called when an image is chosen in the image column. It moves the
// cursor of the file panel to the path and returns the address of the viewer page of the file.
func SetGotoHandler(fn func(path string) (string, error)) {
	mu.Lock()
	gotoHandler = fn
	mu.Unlock()
}

type imageJSON struct {
	Name     string `json:"name"`
	Path     string `json:"path"`
	Current  bool   `json:"current"`
	Selected bool   `json:"selected"`
}

func handleImages(w http.ResponseWriter, r *http.Request) {
	_, _, ok := lookup(r, "/images/")
	mu.Lock()
	fn := listHandler
	mu.Unlock()
	if !ok || fn == nil {
		http.NotFound(w, r)
		return
	}
	items := fn()
	out := make([]imageJSON, len(items))
	mu.Lock()
	clear(listed)
	for i, it := range items {
		out[i] = imageJSON{Name: filepath.Base(it.Path), Path: it.Path, Current: it.Current, Selected: it.Selected}
		listed[it.Path] = true
	}
	mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

func handleGoto(w http.ResponseWriter, r *http.Request) {
	_, _, ok := lookup(r, "/goto/")
	mu.Lock()
	fn := gotoHandler
	path := r.URL.Query().Get("p")
	allowed := listed[path]
	mu.Unlock()
	if !ok || r.Method != http.MethodPost || fn == nil || !allowed {
		http.NotFound(w, r)
		return
	}
	target, err := fn(path)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	_, _ = w.Write([]byte(target))
}

// handleThumb serves a small version of a listed image: its .thumbs thumbnail, the thumbnail embedded in
// a JPEG, or the image itself.
func handleThumb(w http.ResponseWriter, r *http.Request) {
	_, _, ok := lookup(r, "/thumb/")
	mu.Lock()
	path := r.URL.Query().Get("p")
	allowed := listed[path]
	mu.Unlock()
	if !ok || !allowed {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "max-age=300")
	if remote.IsWebDAVPath(path) {
		serveRemoteThumb(w, r, path)
		return
	}
	if t := thumbs.Lookup(path); t != path {
		http.ServeFile(w, r, t) //nolint:gosec // path is from the listed images
		return
	}
	if isJPEG(path) {
		if data := embeddedJPEGThumb(path); data != nil {
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write(data) //nolint:gosec // image bytes
			return
		}
	}
	http.ServeFile(w, r, path) //nolint:gosec // path is from the listed images
}

// serveRemoteThumb serves the thumbnail embedded in a JPEG on WebDAV, other images have none
func serveRemoteThumb(w http.ResponseWriter, r *http.Request, path string) {
	mu.Lock()
	fn := davThumb
	mu.Unlock()
	if fn == nil || !isJPEG(path) {
		http.NotFound(w, r)
		return
	}
	data, err := fn(path)
	if err != nil || len(data) == 0 {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	_, _ = w.Write(data)
}

func embeddedJPEGThumb(path string) []byte {
	f, err := os.Open(path) //nolint:gosec // path is from the listed images
	if err != nil {
		return nil
	}
	defer f.Close()
	x, err := exif.Decode(f)
	if err != nil {
		return nil
	}
	data, err := x.JpegThumbnail()
	if err != nil || len(bytes.TrimSpace(data)) == 0 {
		return nil
	}
	return data
}

// imagesScript adds the image column. The i key shows or hides it, and the choice is remembered.
func imagesScript(token string) string {
	return `<script>
(() => {
  const KEY = 'spf-images';
  const col = document.createElement('div');
  col.id = 'imgs';
  col.hidden = true;
  document.body.appendChild(col);
  const q = encodeURIComponent;
  let images = [];
  const load = () => fetch('/images/` + token + `').then(r => r.ok ? r.json() : []).then(list => {
    images = list;
    col.replaceChildren();
    if (!list.length) {
      const none = document.createElement('div');
      none.className = 'none';
      none.textContent = 'No images';
      col.append(none);
      return;
    }
    list.forEach(it => {
      const d = document.createElement('div');
      d.className = 'th' + (it.current ? ' cur' : '') + (it.selected ? ' sel' : '');
      const img = document.createElement('img');
      img.loading = 'lazy';
      img.src = '/thumb/` + token + `?p=' + q(it.path);
      img.alt = it.name;
      img.onerror = () => { img.style.visibility = 'hidden'; };
      const cap = document.createElement('span');
      cap.textContent = it.name;
      if (it.selected) cap.textContent = '\u2713 ' + it.name;
      d.append(img, cap);
      d.onclick = () => { if (!it.current) go(it.path); };
      col.append(d);
      if (it.current) requestAnimationFrame(() => d.scrollIntoView({block: 'center'}));
    });
  });
  const tag = document.createElement('span');
  tag.textContent = 'image browsing';
  tag.style.cssText = 'margin-left:16px;padding:1px 8px;border-radius:10px;font-size:12px;background:#8957e5;color:#fff';
  tag.hidden = true;
  document.querySelector('header').append(tag);
  const go = (path) => fetch('/goto/` + token + `?p=' + q(path), {method: 'POST'}).then(r => r.ok ? r.text() : null).then(u => { if (u) location.replace(u); });
  // Moves by d images when the column is shown, tells whether it did handle the key
  window.spfImageStep = d => {
    if (col.hidden) return false;
    const cur = images.findIndex(it => it.current);
    const i = Math.max(0, Math.min(images.length - 1, cur + d));
    if (images.length && i !== cur) go(images[i].path);
    return true;
  };
  const show = on => {
    col.hidden = !on;
    tag.hidden = !on;
    col.style.top = document.querySelector('header').offsetHeight + 'px';
    document.body.classList.toggle('has-imgs', on);
    localStorage.setItem(KEY, on ? '1' : '0');
    if (on) load();
  };
  addEventListener('keydown', e => {
    if (e.target instanceof HTMLInputElement || e.key !== 'Tab' || e.ctrlKey || e.metaKey || e.altKey ||
        !document.querySelector('img.img')) return;
    e.preventDefault();
    show(col.hidden);
  });
  if (localStorage.getItem(KEY) === '1') show(true);
})();
</script>`
}
