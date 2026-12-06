package internal

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	variable "github.com/yorukot/superfile/src/config"
	"github.com/yorukot/superfile/src/internal/common"
	"github.com/yorukot/superfile/src/pkg/utils"
)

func TestSidebarFocusedKeys(t *testing.T) {
	curTestDir := filepath.Join(testDir, "TestSidebarFocusedKeys")
	dir1 := filepath.Join(curTestDir, "dir1")
	dir2 := filepath.Join(curTestDir, "dir2")
	utils.SetupDirectories(t, curTestDir, dir1, dir2)

	require.NoError(t, os.MkdirAll(filepath.Dir(variable.PinnedFile), 0o755))
	m := defaultTestModel(dir1)
	require.NoError(t, m.sidebarModel.PinDirectory(dir1, "jk"))
	require.NoError(t, m.sidebarModel.PinDirectory(dir2, "second"))
	m.sidebarModel.UpdateDirectories()
	t.Cleanup(func() {
		_ = m.sidebarModel.UnpinDirectory(dir1, filepath.Base(dir1))
		_ = m.sidebarModel.UnpinDirectory(dir2, filepath.Base(dir2))
	})

	m.focusOnSideBar()
	require.Equal(t, sidebarFocus, m.focusPanel)

	before := m.sidebarModel.GetCurrentDirectoryLocation()
	TeaUpdate(m, utils.TeaRuneKeyMsg("j"))
	assert.NotEqual(t, before, m.sidebarModel.GetCurrentDirectoryLocation(), "j moves down")
	TeaUpdate(m, utils.TeaRuneKeyMsg("k"))
	assert.Equal(t, before, m.sidebarModel.GetCurrentDirectoryLocation(), "k moves up")

	// J and K behave like the list jump hotkeys
	TeaUpdate(m, utils.TeaRuneKeyMsg("J"))
	viaJ := m.sidebarModel.GetCurrentDirectoryLocation()
	TeaUpdate(m, utils.TeaRuneKeyMsg("K"))
	assert.Equal(t, before, m.sidebarModel.GetCurrentDirectoryLocation(), "K undoes J")
	m.sidebarModel.JumpDown()
	assert.Equal(t, m.sidebarModel.GetCurrentDirectoryLocation(), viaJ, "J is the same as the jump down")

	// Jump to a bookmark, then rename it with f2
	require.True(t, m.sidebarModel.SelectShortcut("s"))
	assert.False(t, m.sidebarModel.IsRenaming())
	TeaUpdate(m, utils.TeaRuneKeyMsg(common.Hotkeys.FilePanelItemRename[1]))
	assert.True(t, m.sidebarModel.IsRenaming())
}
