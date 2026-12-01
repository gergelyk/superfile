package preview

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/rwcarlsen/goexif/exif"

	"github.com/yorukot/superfile/src/internal/common"
	"github.com/yorukot/superfile/src/internal/remote"
	"github.com/yorukot/superfile/src/internal/ui/rendering"
)

const (
	// textPreviewBytes is how much of a text file is read for the preview
	textPreviewBytes = 16 * 1024
	// jpegHeadBytes is the size of the first partial read of a JPEG, it holds the headers up to the EXIF segment
	jpegHeadBytes = 1024
	// jpegSegmentHeader is the marker and the length field of a JPEG segment
	jpegSegmentHeader = 4
	jpegAPP1          = 0xE1
	jpegMarkerLen     = 2
	previewFilePerm   = 0o600
	previewDirPerm    = 0o700
)

var errNoThumbnail = errors.New("no embedded thumbnail")

// renderWebDAVPreview previews a file on a WebDAV server without downloading it: the beginning of
// text files, and the embedded thumbnail of JPEG images. Both come from partial reads.
func (m *Model) renderWebDAVPreview(r *rendering.Renderer, itemPath string, info fs.FileInfo,
	width, height, sideAreaWidth int, kittyClear string,
) (string, string) {
	ext := strings.ToLower(filepath.Ext(itemPath))
	switch {
	case info.Size() == 0:
		return r.AddLines(common.FilePreviewEmptyText).Render(), kittyClear
	case isJPEGPath(itemPath):
		thumb, err := cachedPreviewFile(itemPath, info, ".thumb.jpg", davThumbnail)
		if err != nil {
			slog.Debug("No thumbnail for the remote image", "path", itemPath, "error", err)
			return r.AddLines(common.FilePreviewRemoteText).Render(), kittyClear
		}
		return m.renderImagePreview(r, thumb, width, height, sideAreaWidth, kittyClear)
	case common.ImageExtensions[ext] || slices.Contains(common.UnsupportedPreviewFormats, ext):
		return r.AddLines(common.FilePreviewRemoteText).Render(), kittyClear
	}
	head, err := cachedPreviewFile(itemPath, info, "", func(p string) ([]byte, error) {
		return remote.ReadRange(p, 0, textPreviewBytes)
	})
	if err != nil {
		return r.AddLines(renderPreviewError(err)).Render(), kittyClear
	}
	return m.renderTextPreview(r, head, width, height), kittyClear
}

var (
	davRootMu sync.Mutex //nolint:gochecknoglobals // shared app state
	davRoot   string     //nolint:gochecknoglobals // shared app state
)

// davPreviewRoot returns the private directory of this process for the cached remote previews
func davPreviewRoot() (string, error) {
	davRootMu.Lock()
	defer davRootMu.Unlock()
	if davRoot == "" {
		dir, err := os.MkdirTemp("", "spf-davprev-")
		if err != nil {
			return "", err
		}
		davRoot = dir
	}
	return davRoot, nil
}

// CleanUpDavCache removes the cached remote previews
func CleanUpDavCache() {
	davRootMu.Lock()
	root := davRoot
	davRoot = ""
	davRootMu.Unlock()
	if root != "" {
		_ = os.RemoveAll(root)
	}
}

// cachedPreviewFile keeps the bytes that load returns in a temporary file, so that the same remote file is
// requested once. The name of the file keeps the extension of the original, for syntax highlighting.
func cachedPreviewFile(p string, info fs.FileInfo, suffix string, load func(string) ([]byte, error)) (string, error) {
	sum := sha256.Sum256([]byte(p + "|" + info.ModTime().String() + "|" + strconv.FormatInt(info.Size(), 10)))
	root, err := davPreviewRoot()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(root, hex.EncodeToString(sum[:8]))
	target := filepath.Join(dir, filepath.Base(p)+suffix)
	if _, statErr := os.Stat(target); statErr == nil {
		return target, nil
	}
	data, err := load(p)
	if err != nil {
		return "", err
	}
	if err = os.MkdirAll(dir, previewDirPerm); err != nil {
		return "", err
	}
	return target, os.WriteFile(target, data, previewFilePerm)
}

func isJPEGPath(p string) bool {
	ext := strings.ToLower(filepath.Ext(p))
	return ext == ".jpg" || ext == ".jpeg"
}

// embeddedThumbnail returns the thumbnail stored in the EXIF data of a local JPEG
func embeddedThumbnail(p string) ([]byte, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	x, err := exif.Decode(f)
	if err != nil {
		return nil, err
	}
	return x.JpegThumbnail()
}

// DavThumbnail returns the embedded thumbnail of a JPEG on a WebDAV server, using two partial reads
func DavThumbnail(p string) ([]byte, error) {
	return davThumbnail(p)
}

// davThumbnail finds the EXIF segment of a JPEG with a first partial read of the headers, reads the segment
// with a second one and returns the thumbnail inside it.
func davThumbnail(p string) ([]byte, error) {
	return jpegThumbnail(func(off, n int64) ([]byte, error) { return remote.ReadRange(p, off, n) })
}

func jpegThumbnail(read func(off, n int64) ([]byte, error)) ([]byte, error) {
	head, err := read(0, jpegHeadBytes)
	if err != nil {
		return nil, err
	}
	off, size, err := findExifSegment(head)
	if err != nil {
		return nil, err
	}
	segment := head[min(off, len(head)):min(off+size, len(head))]
	if len(segment) < size {
		if segment, err = read(int64(off), int64(size)); err != nil {
			return nil, err
		}
	}
	// The segment alone is enough for the EXIF decoder
	x, err := exif.Decode(bytes.NewReader(append([]byte{0xFF, 0xD8}, segment...)))
	if err != nil {
		return nil, err
	}
	return x.JpegThumbnail()
}

// findExifSegment returns the offset and the size, with the marker, of the APP1 segment of a JPEG
func findExifSegment(head []byte) (int, int, error) {
	if len(head) < 2 || head[0] != 0xFF || head[1] != 0xD8 {
		return 0, 0, errors.New("not a JPEG")
	}
	pos := 2
	for pos+jpegSegmentHeader <= len(head) && head[pos] == 0xFF {
		size := int(head[pos+2])<<8 | int(head[pos+3]) //nolint:mnd // big endian length
		if head[pos+1] == jpegAPP1 {
			if pos+jpegSegmentHeader+len("Exif") <= len(head) &&
				string(head[pos+jpegSegmentHeader:pos+jpegSegmentHeader+len("Exif")]) != "Exif" {
				pos += jpegMarkerLen + size
				continue
			}
			return pos, jpegMarkerLen + size, nil
		}
		if head[pos+1] == 0xDA { //nolint:mnd // start of the image data
			break
		}
		pos += jpegMarkerLen + size
	}
	return 0, 0, errNoThumbnail
}
