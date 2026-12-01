package internal

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/rwcarlsen/goexif/exif"
	"github.com/rwcarlsen/goexif/tiff"

	"github.com/yorukot/superfile/src/internal/archive"
	"github.com/yorukot/superfile/src/internal/ui/notify"
	"github.com/yorukot/superfile/src/internal/ui/viewer"
)

const (
	maxExifValueLen = 80
	// hintBorderRoom is the room around the hint and the count in the bottom border
	hintBorderRoom = 16
)

type exifWalker struct {
	names, values []string
}

func (w *exifWalker) Walk(name exif.FieldName, tag *tiff.Tag) error {
	value := tag.String()
	if unquoted, err := strconv.Unquote(value); err == nil {
		value = unquoted
	}
	value = strings.Join(strings.Fields(value), " ")
	if r := []rune(value); len(r) > maxExifValueLen {
		value = string(r[:maxExifValueLen]) + "..."
	}
	w.names = append(w.names, string(name))
	w.values = append(w.values, value)
	return nil
}

func isJPEG(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext == ".jpg" || ext == ".jpeg"
}

// exifGPS is the GPS location stored in an image
type exifGPS struct {
	lat, lon float64
	ok       bool
}

// readExif returns the names and the values of the EXIF tags of a JPEG file, and its GPS location
func readExif(path string) ([]string, []string, exifGPS, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, exifGPS{}, err
	}
	defer f.Close()
	x, err := exif.Decode(f)
	if err != nil {
		return nil, nil, exifGPS{}, err
	}
	w := &exifWalker{}
	if err := x.Walk(w); err != nil {
		return nil, nil, exifGPS{}, err
	}
	var gps exifGPS
	if lat, lon, err := x.LatLong(); err == nil {
		gps = exifGPS{lat: lat, lon: lon, ok: true}
	}
	return w.names, w.values, gps, nil
}

// exifMapKey handles the map keys of the EXIF dialog
func (m *model) exifMapKey(key string) bool {
	if m.pickerPurpose != pickExif || (key != "g" && key != "m") {
		return false
	}
	m.openExifMap(key)
	return true
}

// openExifMap opens the GPS location of the shown image on a map site
func (m *model) openExifMap(key string) {
	if !m.exifGPS.ok {
		m.showNotify("No GPS location", "The image has no GPS data", notify.NoAction)
		return
	}
	url := viewer.MapURL(key, m.exifGPS.lat, m.exifGPS.lon)
	launchOpen(url)
}

// showExif lists the EXIF tags of the JPEG image under the cursor
func (m *model) showExif() {
	panel := m.getFocusedFilePanel()
	if panel.Empty() {
		return
	}
	item := panel.GetFocusedItem()
	if item.Directory || !isJPEG(item.Name) {
		m.showNotify("No EXIF data", "EXIF data can be shown for JPEG images only", notify.NoAction)
		return
	}
	path, err := materialize(item.Location)
	if err != nil {
		m.showNotify("Cannot read the file", err.Error(), notify.NoAction)
		return
	}
	names, values, gps, err := readExif(path)
	archive.Release(path)
	if err != nil {
		m.showNotify("No EXIF data", fmt.Sprintf("%s: %v", item.Name, err), notify.NoAction)
		return
	}
	if len(names) == 0 {
		m.showNotify("No EXIF data", item.Name+" has no EXIF tags", notify.NoAction)
		return
	}
	m.exifGPS = gps
	m.pickerPurpose = pickExif
	m.editorPicker.Open("EXIF: "+item.Name, names)
	m.editorPicker.SetColumns(make([]string, len(names)), values)
	if gps.ok {
		m.editorPicker.Hint = "g Google Maps | m Mapy.com"
		m.editorPicker.Width = max(m.editorPicker.Width, ansi.StringWidth(m.editorPicker.Hint)+hintBorderRoom)
	}
}
