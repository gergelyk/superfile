package internal

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCopiedPathsText(t *testing.T) {
	repo := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(repo, ".git"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(repo, "sub"), 0o755))
	inside := filepath.Join(repo, "sub", "a.txt")
	outside := filepath.Join(t.TempDir(), "b.txt")
	paths := []string{inside, outside}

	assert.Equal(t, inside+"\n"+outside, copiedPathsText(paths, "absolute"))
	assert.Equal(t, "a\nb", copiedPathsText(paths, "names"))
	assert.Equal(t, "a.txt\nb.txt", copiedPathsText(paths, "full"))
	assert.Equal(t, filepath.Join("sub", "a.txt")+"\n"+outside, copiedPathsText(paths, "git"))
}
