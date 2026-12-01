// Package thumbs creates and finds the thumbnails of images, kept in a .thumbs directory next to the images.
package thumbs

import (
	"crypto/md5" //nolint:gosec // names of thumbnails, not security
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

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

// Path returns where the thumbnail of the image is kept: .thumbs/name.md5sum.suffix, where the checksum
// is the MD5 of the original image. An empty string is returned if the image cannot be read.
func Path(original string) string {
	sum, err := checksum(original)
	if err != nil {
		return ""
	}
	return pathFor(original, sum)
}

func pathFor(original, sum string) string {
	base := filepath.Base(original)
	ext := filepath.Ext(base)
	return filepath.Join(filepath.Dir(original), Dir, strings.TrimSuffix(base, ext)+"."+sum+ext)
}

type sumKey struct {
	path string
	size int64
	mod  time.Time
}

//nolint:gochecknoglobals // cache of checksums, so previews do not read the images again
var sums sync.Map

// checksum returns the MD5 of the file, remembered while the size and modification time do not change
func checksum(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	key := sumKey{path, info.Size(), info.ModTime()}
	if v, ok := sums.Load(key); ok {
		if s, isStr := v.(string); isStr {
			return s, nil
		}
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := md5.New() //nolint:gosec // names of thumbnails, not security
	if _, err = io.Copy(h, f); err != nil {
		return "", err
	}
	sum := hex.EncodeToString(h.Sum(nil))
	sums.Store(key, sum)
	return sum, nil
}

// Lookup returns the thumbnail of the image if there is an up to date one, or the image itself otherwise.
// A thumbnail is up to date when the checksum in its name is the one of the image.
func Lookup(original string) string {
	if !Supported(original) {
		return original
	}
	thumb := Path(original)
	if thumb == "" {
		return original
	}
	if ti, err := os.Stat(thumb); err != nil || !ti.Mode().IsRegular() {
		return original
	}
	return thumb
}

// Generate makes the thumbnail of the image, unless an up to date one exists. Images that are not larger
// than the maximum size keep it. It tells whether a thumbnail was made.
func Generate(original string) (bool, error) {
	if !Supported(original) {
		return false, fmt.Errorf("thumbnails of %s are not supported", filepath.Base(original))
	}
	thumb := Path(original)
	if thumb == "" {
		return false, fmt.Errorf("cannot read %s", filepath.Base(original))
	}
	if Lookup(original) == thumb {
		return false, nil
	}
	img, err := imaging.Open(original, imaging.AutoOrientation(true))
	if err != nil {
		return false, err
	}
	if b := img.Bounds(); b.Dx() > MaxWidth || b.Dy() > MaxHeight {
		img = imaging.Fit(img, MaxWidth, MaxHeight, imaging.Lanczos)
	}
	if err = os.MkdirAll(filepath.Dir(thumb), dirPerm); err != nil {
		return false, err
	}
	return true, imaging.Save(img, thumb)
}

// Clean removes the thumbnails in the directory that are outdated or whose image is gone. Files of
// the older naming without a checksum count as outdated. It returns how many were removed.
func Clean(dir string) int {
	entries, err := os.ReadDir(filepath.Join(dir, Dir))
	if err != nil {
		return 0
	}
	removed := 0
	for _, e := range entries {
		if e.IsDir() || !Supported(e.Name()) {
			continue
		}
		if original, sum, ok := parseName(e.Name()); ok {
			if current, sumErr := checksum(filepath.Join(dir, original)); sumErr == nil && current == sum {
				continue
			}
		}
		if os.Remove(filepath.Join(dir, Dir, e.Name())) == nil {
			removed++
		}
	}
	return removed
}

// parseName splits name.md5sum.suffix into the name of the image and the checksum
func parseName(thumb string) (string, string, bool) {
	ext := filepath.Ext(thumb)
	stem := strings.TrimSuffix(thumb, ext)
	i := strings.LastIndex(stem, ".")
	if i < 0 {
		return "", "", false
	}
	sum := stem[i+1:]
	if len(sum) != md5.Size*2 || strings.Trim(sum, "0123456789abcdef") != "" {
		return "", "", false
	}
	return stem[:i] + ext, sum, true
}

// Status tells whether the directory has a thumbnails directory and whether its thumbnails are up to date:
// every image has one and none of them is outdated or left without its image.
func Status(dir string) (bool, bool) {
	thumbEntries, err := os.ReadDir(filepath.Join(dir, Dir))
	if err != nil {
		return false, false
	}
	return true, imagesHaveThumbs(dir) && thumbsAreCurrent(dir, thumbEntries)
}

func imagesHaveThumbs(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return true
	}
	for _, e := range entries {
		if e.IsDir() || !Supported(e.Name()) {
			continue
		}
		original := filepath.Join(dir, e.Name())
		if thumb := Path(original); thumb != "" && Lookup(original) != thumb {
			return false
		}
	}
	return true
}

func thumbsAreCurrent(dir string, thumbEntries []os.DirEntry) bool {
	for _, e := range thumbEntries {
		if e.IsDir() || !Supported(e.Name()) {
			continue
		}
		original, sum, ok := parseName(e.Name())
		if !ok {
			return false
		}
		if current, err := checksum(filepath.Join(dir, original)); err != nil || current != sum {
			return false
		}
	}
	return true
}
