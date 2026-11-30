package metadata

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/barasher/go-exiftool"

	"github.com/yorukot/superfile/src/internal/common"
	"github.com/yorukot/superfile/src/internal/remote"
)

type Metadata struct {
	// Stores key value pairs
	data     [][2]string
	infoMsg  string
	filepath string

	// Raw mode, to allow rendering permissions in different formats
	mode    os.FileMode
	hasMode bool
}

func NewMetadata(data [][2]string, filepath string, infoMsg string) Metadata {
	return Metadata{
		data:     data,
		filepath: filepath,
		infoMsg:  infoMsg,
	}
}

func (m Metadata) GetPath() string {
	return m.filepath
}

func (m Metadata) GetData() [][2]string {
	return m.data
}

func (m Metadata) GetValue(key string) (string, error) {
	for _, pair := range m.data {
		if pair[0] == key {
			return pair[1], nil
		}
	}

	return "", fmt.Errorf("key %s not found", key)
}

// Note : We dont use map[string]string, as metadata
// 1 -> We dont need to support get(key) yet. Only usage is via iterating the whole list
// 2 -> We need custom ordering

func sortMetadata(meta [][2]string) {
	sort.SliceStable(meta, func(i, j int) bool {
		pi, iOkay := sortPriority[meta[i][0]]
		pj, jOkay := sortPriority[meta[j][0]]

		// Both are priority fields
		if iOkay && jOkay {
			return pi < pj
		}
		// i is a priority field, and j is not
		if iOkay {
			return true
		}

		// j is a priority field, and i is not
		if jOkay {
			return false
		}

		// None of them are priority fields, sort with name
		return meta[i][0] < meta[j][0]
	})
}

func GetMetadata(filePath string, metadataFocused bool, et *exiftool.Exiftool) Metadata {
	meta := getMetaDataUnsorted(filePath, metadataFocused, et)
	sortMetadata(meta.data)
	return meta
}

func getSymLinkMetaData(filePath string) Metadata {
	res := Metadata{
		filepath: filePath,
	}
	// The target is shown as stored in the link, without resolving it
	linkTarget, readErr := os.Readlink(filePath)
	if _, resolveErr := filepath.EvalSymlinks(filePath); readErr != nil || resolveErr != nil {
		res.infoMsg = linkFileBrokenMsg
	} else {
		res.data = append(res.data, [2]string{keySymlink, linkTarget})
	}
	return res
}

// getRemoteMetaData shows only what the server tells in a directory listing
func getRemoteMetaData(filePath string) Metadata {
	res := Metadata{filepath: filePath}
	info, err := remote.LstatCached(filePath)
	if errors.Is(err, remote.ErrLoading) {
		info, err = remote.Lstat(filePath)
	}
	if err != nil {
		res.infoMsg = fileStatErrorMsg
		return res
	}
	size := [2]string{keySize, common.FormatFileSize(info.Size())}
	if info.IsDir() {
		size = [2]string{keySize, "-"}
	}
	res.data = append(res.data,
		[2]string{keyName, info.Name()},
		size,
		[2]string{keyDataModified, info.ModTime().String()},
		[2]string{keyPermissions, formatPermissions(info.Mode())},
		[2]string{keyFileType, simpleFileType(info)},
	)
	return res
}

func getMetaDataUnsorted(filePath string, metadataFocused bool, et *exiftool.Exiftool) Metadata {
	res := Metadata{
		filepath: filePath,
	}

	if remote.IsPath(filePath) {
		return getRemoteMetaData(filePath)
	}

	fileInfo, err := os.Lstat(filePath)
	if err != nil {
		res.infoMsg = fileStatErrorMsg
		return res
	}
	if fileInfo.Mode()&os.ModeSymlink != 0 {
		return getSymLinkMetaData(filePath)
	}
	// Add basic metadata information irrespective of what is fetched from exiftool
	// Note : we prioritize these while sorting Metadata
	name := [2]string{keyName, fileInfo.Name()}
	// stat size of a directory inode is not the size of its contents
	size := [2]string{keySize, formatSizes(fileInfo.Size(), getSizeOnDisk(fileInfo))}
	if fileInfo.IsDir() {
		size = [2]string{keySize, dirSizeUnfocusedMsg}
	}
	modifyDate := [2]string{keyDataModified, fileInfo.ModTime().String()}
	permissions := [2]string{keyPermissions, formatPermissions(fileInfo.Mode())}
	ownerVal, groupVal := getOwnerAndGroup(fileInfo)
	ownerGroup := [2]string{keyOwnerGroup, ownerVal + " / " + groupVal}

	if fileInfo.IsDir() && metadataFocused {
		// TODO : Calling dirSize() could be expensive for large directories, as it recursively
		// walks the entire tree. For now we have async approach of loading metadata,
		// and its only loaded when metadata panel is focused.
		usage := DiskUsage([]string{filePath})
		size = [2]string{keySize, formatSizes(usage.Apparent, usage.Disk)}
	}
	res.data = append(res.data, name, size, modifyDate, permissions, ownerGroup)
	if created, ok := getCreationTime(filePath, fileInfo); ok {
		res.data = append(res.data, [2]string{keyDateCreated, created.String()})
	}
	res.mode = fileInfo.Mode()
	res.hasMode = true

	if fileType, ok := getFileType(filePath); ok {
		res.data = append(res.data, [2]string{keyFileType, fileType})
	}

	if attrVal, ok := getFileAttributes(filePath); ok {
		attrs := [2]string{keyAttributes, attrVal}
		res.data = append(res.data, attrs)
	}

	if fileInfo.Mode().IsRegular() {
		if arch, err := GetBinaryArchitecture(filePath); err == nil {
			archData := [2]string{keyArchitecture, arch}
			res.data = append(res.data, archData)
		}
	}

	updateExiftoolMetadata(filePath, et, &res)

	if fileInfo.Mode().IsRegular() && common.Config.EnableMD5Checksum {
		// Calculate MD5 checksum
		checksum, err := calculateMD5Checksum(filePath)
		if err != nil {
			slog.Error("Error calculating MD5 checksum", "error", err)
		} else {
			md5Data := [2]string{keyMd5Checksum, checksum}
			res.data = append(res.data, md5Data)
		}
	}

	return res
}

func updateExiftoolMetadata(filePath string, et *exiftool.Exiftool, res *Metadata) {
	if !common.Config.Metadata || et == nil {
		return
	}
	fileInfos := et.ExtractMetadata(filePath)

	for _, fileInfo := range fileInfos {
		if fileInfo.Err != nil {
			res.infoMsg = etFetchErrorMsg
			slog.Error("Error while return metadata function", "fileInfo", fileInfo, "error", fileInfo.Err)
			continue
		}
		for k, v := range fileInfo.Fields {
			res.data = append(res.data, [2]string{k, fmt.Sprintf("%v", v)})
		}
	}
}

// simpleFileType describes a remote entry without running `file` on the server
func simpleFileType(info os.FileInfo) string {
	switch {
	case info.IsDir():
		return "Directory"
	case info.Mode()&os.ModeSymlink != 0:
		return "Symbolic link"
	case !info.Mode().IsRegular():
		return "Special file"
	}
	if ext := strings.TrimPrefix(filepath.Ext(info.Name()), "."); ext != "" {
		return strings.ToUpper(ext) + " file"
	}
	return "File"
}
