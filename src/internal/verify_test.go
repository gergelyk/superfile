package internal

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWriteAndVerifyMD5(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.txt"), filepath.Join(dir, "b.txt")
	require.NoError(t, os.WriteFile(a, []byte("hi\n"), 0o600))
	require.NoError(t, os.WriteFile(b, []byte("yo\n"), 0o600))

	require.Empty(t, writeMD5s([]string{a, b}, md5FileName))
	sums := filepath.Join(dir, md5FileName)
	content, err := os.ReadFile(sums)
	require.NoError(t, err)
	assert.Contains(t, string(content), "764efa883dda1e11db47671c4a3bbd9e  a.txt\n")
	assert.Contains(t, string(content), "  b.txt\n")

	msg, ok := verifyChecksums(sums).(VerifyDoneMsg)
	require.True(t, ok)
	assert.Contains(t, msg.title, "match")

	require.NoError(t, os.WriteFile(b, []byte("changed"), 0o600))
	require.NoError(t, os.Remove(a))
	msg, _ = verifyChecksums(sums).(VerifyDoneMsg)
	assert.Contains(t, msg.title, "NOT")
	assert.Contains(t, msg.text, "a.txt: MISSING")
	assert.Contains(t, msg.text, "b.txt: FAILED")
}
