package internal

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/rwcarlsen/goexif/exif"
	"github.com/rwcarlsen/goexif/tiff"

	"github.com/yorukot/superfile/src/internal/ui/notify"
)

const maxExifValueLen = 80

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

// readExif returns the names and the values of the EXIF tags of a JPEG file
func readExif(path string) ([]string, []string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	x, err := exif.Decode(f)
	if err != nil {
		return nil, nil, err
	}
	w := &exifWalker{}
	if err := x.Walk(w); err != nil {
		return nil, nil, err
	}
	return w.names, w.values, nil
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
	names, values, err := readExif(path)
	if err != nil {
		m.showNotify("No EXIF data", fmt.Sprintf("%s: %v", item.Name, err), notify.NoAction)
		return
	}
	if len(names) == 0 {
		m.showNotify("No EXIF data", item.Name+" has no EXIF tags", notify.NoAction)
		return
	}
	m.pickerPurpose = pickExif
	m.editorPicker.Open("EXIF: "+item.Name, names)
	m.editorPicker.SetColumns(make([]string, len(names)), values)
}
