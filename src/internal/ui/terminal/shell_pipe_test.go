//go:build !windows

package terminal

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRemoveShellPipe(t *testing.T) {
	dir := t.TempDir()
	fifo := filepath.Join(dir, "pipe")
	regular := filepath.Join(dir, "file")
	require.NoError(t, mkfifo(fifo))
	require.NoError(t, os.WriteFile(regular, nil, 0o600))

	trackShellPipe(fifo)
	removeShellPipe(fifo)
	removeShellPipe(regular)

	assert.NoFileExists(t, fifo)
	assert.FileExists(t, regular)
}
