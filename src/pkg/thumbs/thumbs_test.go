package thumbs

import (
	"image"
	"os"
	"path/filepath"
	"testing"

	"github.com/disintegration/imaging"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGenerateAndLookup(t *testing.T) {
	dir := t.TempDir()
	big := filepath.Join(dir, "big.png")
	require.NoError(t, imaging.Save(image.NewRGBA(image.Rect(0, 0, 3200, 800)), big))
	small := filepath.Join(dir, "small.png")
	require.NoError(t, imaging.Save(image.NewRGBA(image.Rect(0, 0, 100, 50)), small))

	assert.Equal(t, big, Lookup(big))
	made, err := Generate(big)
	require.NoError(t, err)
	assert.True(t, made)
	_, err = Generate(small)
	require.NoError(t, err)
	assert.Equal(t, Path(big), Lookup(big))
	assert.Regexp(t, `big\.[0-9a-f]{32}\.png$`, Lookup(big))
	made, err = Generate(big)
	require.NoError(t, err)
	assert.False(t, made, "an up to date thumbnail is kept")

	b, err := imaging.Open(Lookup(big))
	require.NoError(t, err)
	assert.Equal(t, MaxWidth, b.Bounds().Dx())
	s, err := imaging.Open(Lookup(small))
	require.NoError(t, err)
	assert.Equal(t, 100, s.Bounds().Dx())

	// A changed image makes its thumbnail outdated, and Clean removes it with the ones of missing images
	oldThumb := Path(big)
	require.NoError(t, imaging.Save(image.NewRGBA(image.Rect(0, 0, 3200, 900)), big))
	assert.Equal(t, big, Lookup(big))
	require.NoError(t, os.Remove(small))
	require.NoError(t, os.WriteFile(filepath.Join(dir, Dir, "legacy.png"), []byte("x"), 0o600))
	assert.Equal(t, 3, Clean(dir))
	assert.NoFileExists(t, oldThumb)

	_, err = Generate(filepath.Join(dir, "x.txt"))
	assert.Error(t, err)
}
