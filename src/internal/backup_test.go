package internal

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBackupAndRestoreFile(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "a.txt")
	require.NoError(t, os.WriteFile(f, []byte("one"), 0o600))

	b1, err := makeBackup(f)
	require.NoError(t, err)
	assert.Equal(t, f+".b01", b1)
	b2, err := makeBackup(f)
	require.NoError(t, err)
	assert.Equal(t, f+".b02", b2)

	require.NoError(t, os.WriteFile(f, []byte("two"), 0o600))
	require.NoError(t, restoreBackup(b1, f))
	got, err := os.ReadFile(f)
	require.NoError(t, err)
	assert.Equal(t, "one", string(got))
}

func TestBackupAndRestoreDir(t *testing.T) {
	dir := t.TempDir()
	d := filepath.Join(dir, "proj")
	require.NoError(t, os.MkdirAll(filepath.Join(d, "sub"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(d, "sub", "x"), []byte("x"), 0o600))

	b, err := makeBackup(d)
	require.NoError(t, err)
	assert.Equal(t, d+".b01", b)
	assert.True(t, isDirBackup(b, "proj"))

	require.NoError(t, os.RemoveAll(d))
	require.NoError(t, restoreBackup(b, d))
	got, err := os.ReadFile(filepath.Join(d, "sub", "x"))
	require.NoError(t, err)
	assert.Equal(t, "x", string(got))
	assert.NoFileExists(t, filepath.Join(dir, ".proj.spf-restore"))
}

func TestNextBackupPathUsesHighestNumber(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "a.txt")
	for _, n := range []string{"a.txt", "a.txt.b03", "a.txt.b05", "a.txt.bak", "other.b09"} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, n), nil, 0o600))
	}
	next, err := nextBackupPath(f)
	require.NoError(t, err)
	assert.Equal(t, f+".b06", next)
}
