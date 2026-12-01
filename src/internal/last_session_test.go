package internal

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	variable "github.com/yorukot/superfile/src/config"
)

func TestLoadLastSession(t *testing.T) {
	file := filepath.Join(t.TempDir(), "lastpanels.json")
	orig := variable.LastPanelsFile
	variable.LastPanelsFile = file                       //nolint:reassign // test uses its own file
	t.Cleanup(func() { variable.LastPanelsFile = orig }) //nolint:reassign // restore
	require.NoError(t, os.WriteFile(file, []byte(`{"panels":["/a","/b","/c"],"focused":1}`), 0o600))

	paths, focused, _ := LoadLastSession(false)
	assert.Equal(t, []string{"/a", "", "/c"}, paths)
	assert.Equal(t, 1, focused)

	paths, focused, _ = LoadLastSession(true)
	assert.Equal(t, []string{"/a", "/b", "/c"}, paths)
	assert.Equal(t, 1, focused)
}
