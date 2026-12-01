package viewer

import (
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strconv"

	"github.com/rwcarlsen/goexif/exif"
)

// MapURL returns the address of a map site that shows the location. The key is "g" for Google Maps,
// and "m" for mapy.com.
func MapURL(key string, lat, lon float64) string {
	la := strconv.FormatFloat(lat, 'f', -1, 64)
	lo := strconv.FormatFloat(lon, 'f', -1, 64)
	if key == "m" {
		return "https://mapy.com/en/zakladni?x=" + lo + "&y=" + la + "&z=16&source=coor&id=" + lo + "%2C" + la
	}
	return "https://www.google.com/maps?q=" + la + "," + lo
}

// gpsOf reads the GPS location stored in an image
func gpsOf(path string) (float64, float64, bool) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, false
	}
	defer f.Close()
	x, err := exif.Decode(f)
	if err != nil {
		return 0, 0, false
	}
	lat, lon, err := x.LatLong()
	return lat, lon, err == nil
}

// openInBrowser opens the address in the default browser, not in a viewer window
func openInBrowser(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("cannot open the browser: %w", err)
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

func handleMap(w http.ResponseWriter, r *http.Request) {
	e, _, ok := lookup(r, "/map/")
	site := r.URL.Query().Get("s")
	if !ok || r.Method != http.MethodPost || e.path == "" || (site != "g" && site != "m") {
		http.NotFound(w, r)
		return
	}
	lat, lon, found := gpsOf(e.path)
	if !found {
		http.Error(w, "The image has no GPS data", http.StatusNotFound)
		return
	}
	if err := openInBrowser(MapURL(site, lat, lon)); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

// mapsScript opens the GPS location of the image on g (Google Maps) and m (mapy.com)
func mapsScript(token string) string {
	return `<script>
addEventListener('keydown', e => {
  if (e.target instanceof HTMLInputElement || (e.key !== 'g' && e.key !== 'm') || e.ctrlKey || e.metaKey ||
      e.altKey || e.shiftKey || !document.querySelector('img.img')) return;
  e.preventDefault();
  fetch('/map/` + token + `?s=' + e.key, {method: 'POST'}).then(r => { if (!r.ok) r.text().then(t => alert(t)); });
});
</script>`
}
