package thumbs

import (
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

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
	require.NoError(t, Generate(big))
	require.NoError(t, Generate(small))
	assert.Equal(t, filepath.Join(dir, Dir, "big.png"), Lookup(big))

	b, err := imaging.Open(Lookup(big))
	require.NoError(t, err)
	assert.Equal(t, MaxWidth, b.Bounds().Dx())
	s, err := imaging.Open(Lookup(small))
	require.NoError(t, err)
	assert.Equal(t, 100, s.Bounds().Dx())

	// A thumbnail older than the image is stale
	old := os.Chtimes(Path(big), mustTime(-1), mustTime(-1))
	require.NoError(t, old)
	assert.Equal(t, big, Lookup(big))

	assert.Error(t, Generate(filepath.Join(dir, "x.txt")))
}

func mustTime(days int) time.Time { return time.Now().AddDate(0, 0, days) }
