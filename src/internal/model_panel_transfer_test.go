package internal

import (
	tea "charm.land/bubbletea/v2"

	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	variable "github.com/yorukot/superfile/src/config"
	"github.com/yorukot/superfile/src/internal/ui/filepanel"
	"github.com/yorukot/superfile/src/pkg/utils"
)

func TestPanelNumberLabel(t *testing.T) {
	assert.Equal(t, "1", filepanel.PanelNumberLabel(0))
	assert.Equal(t, "9", filepanel.PanelNumberLabel(8))
	assert.Equal(t, "0", filepanel.PanelNumberLabel(9))
	assert.Empty(t, filepanel.PanelNumberLabel(10))
}

func TestTransferToPanel(t *testing.T) {
	curTestDir := filepath.Join(testDir, "TestTransferToPanel")
	dir1 := filepath.Join(curTestDir, "dir1")
	dir2 := filepath.Join(curTestDir, "dir2")
	file1 := filepath.Join(dir1, "file1.txt")
	setup := func(t *testing.T) *TeaProg {
		t.Helper()
		utils.SetupDirectories(t, curTestDir, dir1, dir2)
		utils.SetupFiles(t, file1)
		t.Cleanup(func() { os.RemoveAll(curTestDir) })
		p := NewTestTeaProgWithEventLoop(t, defaultTestModel(dir1, dir2))
		require.Equal(t, 2, p.getModel().fileModel.PanelCount())
		return p
	}

	t.Run("Copy with c in the shift+number dialog", func(t *testing.T) {
		p := setup(t)
		p.SendKey("@")
		p.SendKey("c")
		assert.Eventually(t, func() bool {
			_, err := os.Lstat(filepath.Join(dir2, "file1.txt"))
			return err == nil
		}, DefaultTestTimeout, DefaultTestTick)
		assert.FileExists(t, file1)
	})

	t.Run("Move with m in the shift+number dialog", func(t *testing.T) {
		p := setup(t)
		p.SendKey("@")
		p.SendKey("m")
		assert.Eventually(t, func() bool {
			_, err := os.Lstat(filepath.Join(dir2, "file1.txt"))
			return err == nil
		}, DefaultTestTimeout, DefaultTestTick)
		assert.NoFileExists(t, file1)
	})

	t.Run("Nonexistent panel is ignored", func(t *testing.T) {
		p := setup(t)
		assert.Nil(t, p.getModel().getTransferToPanelCmd(5, false))
		assert.Nil(t, p.getModel().getTransferToPanelCmd(0, false))
	})

	t.Run("Panels in same directory are ignored", func(t *testing.T) {
		utils.SetupDirectories(t, curTestDir, dir1)
		utils.SetupFiles(t, file1)
		t.Cleanup(func() { os.RemoveAll(curTestDir) })
		m := defaultTestModel(dir1, dir1)
		assert.Nil(t, m.getTransferToPanelCmd(1, false))
		assert.Nil(t, m.getTransferToPanelCmd(1, true))
	})

	t.Run("Number is on the top right border", func(t *testing.T) {
		utils.SetupDirectories(t, curTestDir, dir1, dir2)
		t.Cleanup(func() { os.RemoveAll(curTestDir) })
		m := defaultTestModel(dir1, dir2)
		panel := &m.fileModel.FilePanels[1]
		top := strings.Split(ansi.Strip(panel.Render(false, 1)), "\n")[0]
		assert.Contains(t, top, " 2 ")
		before, _, _ := strings.Cut(top, " 2 ")
		assert.Greater(t, ansi.StringWidth(before), ansi.StringWidth(top)/2)
	})
}

func TestTransferDoesNotOverwrite(t *testing.T) {
	curTestDir := filepath.Join(testDir, "TestTransferNoOverwrite")
	dir1 := filepath.Join(curTestDir, "dir1")
	dir2 := filepath.Join(curTestDir, "dir2")
	file1 := filepath.Join(dir1, "file1.txt")
	existing := filepath.Join(dir2, "file1.txt")
	for _, choice := range []tea.KeyPressMsg{{Code: 'c', Text: "c"}, {Code: 'm', Text: "m"}} {
		utils.SetupDirectories(t, curTestDir, dir1, dir2)
		utils.SetupFilesWithData(t, []byte("new"), file1)
		utils.SetupFilesWithData(t, []byte("old"), existing)
		p := NewTestTeaProgWithEventLoop(t, defaultTestModel(dir1, dir2))
		p.SendKey("@")
		p.Send(choice)
		p.SendKey("n")
		renamed := filepath.Join(dir2, "file1-1.txt")
		assert.Eventually(t, func() bool {
			_, err := os.Lstat(renamed)
			return err == nil
		}, DefaultTestTimeout, DefaultTestTick)
		data, err := os.ReadFile(existing)
		require.NoError(t, err)
		assert.Equal(t, "old", string(data))
		os.RemoveAll(curTestDir)
	}
}

func TestFirstPanelTransferAndCloseOthers(t *testing.T) {
	curTestDir := filepath.Join(testDir, "TestFirstPanelTransfer")
	dir1 := filepath.Join(curTestDir, "dir1")
	dir2 := filepath.Join(curTestDir, "dir2")
	dir3 := filepath.Join(curTestDir, "dir3")
	utils.SetupDirectories(t, curTestDir, dir1, dir2, dir3)
	utils.SetupFiles(t, filepath.Join(dir1, "a.txt"), filepath.Join(dir2, "b.txt"))
	t.Cleanup(func() { os.RemoveAll(curTestDir) })

	m := defaultTestModel(dir1, dir2, dir3)
	// From another panel the target is always the first one
	m.fileModel.FocusPanel(1)
	m.askTransferToNextPanel(false)
	require.NotNil(t, m.pendingTransfer)
	assert.Equal(t, 0, m.pendingTransfer.targetIndex)

	// From the first one it is ambiguous with more than two panels
	m.pendingTransfer = nil
	m.fileModel.FocusPanel(0)
	m.askTransferToNextPanel(false)
	assert.Nil(t, m.pendingTransfer)

	m.fileModel.CloseOtherPanels()
	assert.Equal(t, 1, m.fileModel.PanelCount())
	assert.Equal(t, 0, m.fileModel.FocusedPanelIndex)
}

func TestNextHomeCycleDir(t *testing.T) {
	home := variable.HomeDir
	assert.Equal(t, "/", nextHomeCycleDir(home, "/tmp/x"))
	assert.Equal(t, "/tmp/x", nextHomeCycleDir("/", "/tmp/x"))
	assert.Equal(t, home, nextHomeCycleDir("/tmp/x", "/tmp/x"))
	assert.Equal(t, home, nextHomeCycleDir("/", "/"))
}

func TestTransferOverwriteChoices(t *testing.T) {
	curTestDir := filepath.Join(testDir, "TestTransferOverwrite")
	dir1 := filepath.Join(curTestDir, "dir1")
	dir2 := filepath.Join(curTestDir, "dir2")
	file1 := filepath.Join(dir1, "file1.txt")
	existing := filepath.Join(dir2, "file1.txt")
	for _, tc := range []struct {
		answer    string
		content   string
		srcExists bool
	}{
		{"y", "new", false},
		{"Y", "new", false},
		{"N", "old", false},
		{"c", "old", true},
	} {
		utils.SetupDirectories(t, curTestDir, dir1, dir2)
		utils.SetupFilesWithData(t, []byte("new"), file1)
		utils.SetupFilesWithData(t, []byte("old"), existing)
		p := NewTestTeaProgWithEventLoop(t, defaultTestModel(dir1, dir2))
		p.SendKey("@")
		p.Send(tea.KeyPressMsg{Code: 'm', Text: "m"})
		p.SendKey(tc.answer)
		assert.Eventually(t, func() bool {
			data, err := os.ReadFile(existing)
			_, srcErr := os.Lstat(file1)
			return err == nil && string(data) == tc.content && (srcErr == nil) == tc.srcExists
		}, DefaultTestTimeout, DefaultTestTick, tc.answer)
		os.RemoveAll(curTestDir)
	}
}

func TestTransferIterateDirectoryConflict(t *testing.T) {
	curTestDir := filepath.Join(testDir, "TestTransferIterate")
	dir1 := filepath.Join(curTestDir, "dir1")
	dir2 := filepath.Join(curTestDir, "dir2")
	srcSub := filepath.Join(dir1, "sub")
	dstSub := filepath.Join(dir2, "sub")
	utils.SetupDirectories(t, curTestDir, dir1, dir2, srcSub, dstSub)
	utils.SetupFilesWithData(t, []byte("new"), filepath.Join(srcSub, "a.txt"), filepath.Join(srcSub, "b.txt"))
	utils.SetupFilesWithData(t, []byte("old"), filepath.Join(dstSub, "a.txt"), filepath.Join(dstSub, "keep.txt"))
	p := NewTestTeaProgWithEventLoop(t, defaultTestModel(dir1, dir2))
	p.SendKey("@")
	p.Send(tea.KeyPressMsg{Code: 'm', Text: "m"})
	p.SendKey("i")
	p.SendKey("n")
	assert.Eventually(t, func() bool {
		a, _ := os.ReadFile(filepath.Join(dstSub, "a.txt"))
		b, _ := os.ReadFile(filepath.Join(dstSub, "b.txt"))
		k, _ := os.ReadFile(filepath.Join(dstSub, "keep.txt"))
		_, srcErr := os.Lstat(srcSub)
		return string(a) == "old" && string(b) == "new" && string(k) == "old" && os.IsNotExist(srcErr)
	}, DefaultTestTimeout, DefaultTestTick)
}

func TestTransferIterateScopesNone(t *testing.T) {
	curTestDir := filepath.Join(testDir, "TestTransferIterateScope")
	dir1 := filepath.Join(curTestDir, "dir1")
	dir2 := filepath.Join(curTestDir, "dir2")
	srcSub := filepath.Join(dir1, "sub")
	dstSub := filepath.Join(dir2, "sub")
	utils.SetupDirectories(t, curTestDir, dir1, dir2, srcSub, dstSub)
	utils.SetupFilesWithData(t, []byte("new"), filepath.Join(srcSub, "a.txt"), filepath.Join(dir1, "z.txt"))
	utils.SetupFilesWithData(t, []byte("old"), filepath.Join(dstSub, "a.txt"), filepath.Join(dir2, "z.txt"))
	p := NewTestTeaProgWithEventLoop(t, defaultTestModel(dir1, dir2))
	p.SendKey("A")
	p.SendKey("@")
	p.Send(tea.KeyPressMsg{Code: 'm', Text: "m"})
	p.SendKey("i")
	p.SendKey("N")
	p.SendKey("y")
	assert.Eventually(t, func() bool {
		a, _ := os.ReadFile(filepath.Join(dstSub, "a.txt"))
		z, _ := os.ReadFile(filepath.Join(dir2, "z.txt"))
		return string(a) == "old" && string(z) == "new"
	}, DefaultTestTimeout, DefaultTestTick)
}
