package internal

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/yorukot/superfile/src/internal/ui/processbar"
)

func TestCopyFileCancellable(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	dst := filepath.Join(dir, "dst")
	require.NoError(t, os.WriteFile(src, []byte("data"), 0o600))
	info, err := os.Stat(src)
	require.NoError(t, err)

	err = copyFileCancellable(src, dst, info, func() bool { return true })
	require.ErrorIs(t, err, processbar.ErrCancelled)
	assert.NoFileExists(t, dst)

	require.NoError(t, copyFileCancellable(src, dst, info, func() bool { return false }))
	assert.FileExists(t, dst)
}
