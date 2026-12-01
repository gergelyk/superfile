package remote

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseLsLine(t *testing.T) {
	info, target, ok := parseLsLine("-rwxr-xr-x 1 0 0 1234 2024-01-02 03:04:05.123456789 +0100 my file.txt")
	require.True(t, ok)
	assert.Equal(t, "my file.txt", info.Name())
	assert.Equal(t, int64(1234), info.Size())
	assert.Equal(t, os.FileMode(0o755), info.Mode())
	assert.Empty(t, target)

	info, target, ok = parseLsLine(
		"lrwxrwxrwx    1 0        0               7 2024-01-02 03:04:05 +0000 bin -> usr/bin",
	)
	require.True(t, ok)
	assert.Equal(t, "bin", info.Name())
	assert.NotZero(t, info.Mode()&os.ModeSymlink)
	assert.Equal(t, "usr/bin", target)

	info, _, ok = parseLsLine("drwxrwxrwt 2 0 0 4096 2024-01-02 03:04:05 +0000 tmp")
	require.True(t, ok)
	assert.True(t, info.IsDir())
	assert.NotZero(t, info.Mode()&os.ModeSticky)

	info, _, ok = parseLsLine("crw-rw-rw- 1 0 0 1, 3 2024-01-02 03:04:05 +0000 null")
	require.True(t, ok)
	assert.Equal(t, "null", info.Name())

	_, _, ok = parseLsLine("total 12")
	assert.False(t, ok)
}

func TestContainerHostPath(t *testing.T) {
	h := ContainerHost("web-1")
	p := h.Path("/etc")
	got, rel, ok := Split(p)
	require.True(t, ok)
	assert.Equal(t, h, got)
	assert.Equal(t, "/etc", rel)
	assert.Equal(t, "docker://web-1:/etc", Label(p))
}
