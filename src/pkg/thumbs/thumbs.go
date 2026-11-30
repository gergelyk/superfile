// Package thumbs creates and finds the thumbnails of images, kept in a .thumbs directory next to the images.
package thumbs

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/disintegration/imaging"
)

const (
	// Dir is the name of the directory with the thumbnails
	Dir = ".thumbs"
	// MaxWidth and MaxHeight are the largest sizes of a thumbnail. They fit a full screen viewer window.
	MaxWidth  = 1600
	MaxHeight = 1000

	dirPerm = 0o755
)

//nolint:gochecknoglobals // const
var supported = map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".gif": true}

// Supported tells whether a thumbnail can be made for the file
func Supported(path string) bool {
	return supported[strings.ToLower(filepath.Ext(path))]
}

// Path returns where the thumbnail of the image is kept
func Path(original string) string {
	return filepath.Join(filepath.Dir(original), Dir, filepath.Base(original))
}

// Lookup returns the thumbnail of the image if there is an up to date one, or the image itself otherwise
func Lookup(original string) string {
	if !Supported(original) {
		return original
	}
	thumb := Path(original)
	ti, err := os.Stat(thumb)
	if err != nil || !ti.Mode().IsRegular() {
		return original
	}
	oi, err := os.Stat(original)
	if err != nil || ti.ModTime().Before(oi.ModTime()) {
		return original
	}
	return thumb
}

// Generate makes the thumbnail of the image. Images that are not larger than the maximum size keep it.
func Generate(original string) error {
	if !Supported(original) {
		return fmt.Errorf("thumbnails of %s are not supported", filepath.Base(original))
	}
	img, err := imaging.Open(original, imaging.AutoOrientation(true))
	if err != nil {
		return err
	}
	if b := img.Bounds(); b.Dx() > MaxWidth || b.Dy() > MaxHeight {
		img = imaging.Fit(img, MaxWidth, MaxHeight, imaging.Lanczos)
	}
	thumb := Path(original)
	if err := os.MkdirAll(filepath.Dir(thumb), dirPerm); err != nil {
		return err
	}
	return imaging.Save(img, thumb)
}
