package internal

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/yorukot/superfile/src/internal/archive"
	"github.com/yorukot/superfile/src/internal/ui/processbar"
)

func makeArchiveSources(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	require.NoError(t, os.Mkdir(src, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(src, "f.txt"), []byte("hello hello hello"), 0o600))
	return dir, src
}

func TestCreateArchiveRoundTrip(t *testing.T) {
	if _, err := exec.LookPath("7z"); err != nil {
		t.Log("7z is not installed, skipping it")
	}
	cases := []struct {
		name string
		opts compressOptions
	}{
		{"a.zip", compressOptions{format: formatZip, level: 6}},
		{"b.zip", compressOptions{format: formatZip, level: 0}},
		{"c.zip", compressOptions{format: formatZip, level: 9, password: "pw"}},
		{"d.tar", compressOptions{format: formatTar}},
		{"e.tar.gz", compressOptions{format: formatTgz, level: 9}},
		{"f.7z", compressOptions{format: format7z, level: 5}},
		{"g.7z", compressOptions{format: format7z, level: 1, password: "pw"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if c.opts.format == format7z {
				if _, err := find7z(); err != nil {
					t.Skip("7z is not installed")
				}
			}
			dir, src := makeArchiveSources(t)
			bar := processbar.New()
			target := filepath.Join(dir, c.name)
			require.NoError(t, createArchive([]string{src}, 1, target, "top", c.opts, &bar))

			if c.opts.password != "" {
				require.True(t, archive.NeedsPassword(target))
				require.Error(t, archive.CheckPassword(target, "wrong"))
				require.True(t, archive.NeedsPassword(target))
				require.NoError(t, archive.CheckPassword(target, c.opts.password))
			} else {
				require.False(t, archive.NeedsPassword(target))
			}
			out := filepath.Join(dir, "out")
			require.NoError(t, archive.ExtractAll(target, out))
			data, err := os.ReadFile(filepath.Join(out, "top", "src", "f.txt"))
			require.NoError(t, err)
			require.Equal(t, "hello hello hello", string(data))
		})
	}
}

func TestEncryptedArchiveIsReadOnly(t *testing.T) {
	dir, src := makeArchiveSources(t)
	bar := processbar.New()
	target := filepath.Join(dir, "p.zip")
	require.NoError(t, createArchive([]string{src}, 1, target, "",
		compressOptions{format: formatZip, level: 6, password: "pw"}, &bar))
	require.ErrorIs(t, archive.Delete([]string{target + "/src"}), archive.ErrReadOnly)
}

func TestCompressDialogFormat(t *testing.T) {
	d := &compressDialog{format: formatZip, level: defaultZipLevel}
	d.name.SetValue("photos.zip")
	d.setFormat(format7z)
	require.Equal(t, "photos.7z", d.name.Value())
	require.Equal(t, default7zLevel, d.level)
	d.setFormat(formatTar)
	require.Equal(t, "photos.tar", d.name.Value())
	require.NotContains(t, d.fields(), fieldLevel)
	require.NotContains(t, d.fields(), fieldPassword)
	d.setFormat(formatTgz)
	require.Equal(t, "photos.tar.gz", d.name.Value())
	require.Contains(t, d.fields(), fieldLevel)
}
