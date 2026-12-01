package sidebar

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/yorukot/superfile/src/pkg/utils"
)

func testDir(name, section string) directory {
	return directory{Name: name, Location: "/" + name, Section: section}
}

func columnTestModel() Model {
	home, pinned, remote, disk := utils.SidebarSectionHome, utils.SidebarSectionPinned,
		utils.SidebarSectionRemote, utils.SidebarSectionDisks
	return Model{
		directories: []directory{
			homeDividerDir, // 0
			testDir("a", home),
			testDir("b", home),
			pinnedDividerDir, // 3
			testDir("p", pinned),
			remoteDividerDir, // 5
			testDir("r", remote),
			diskDividerDir, // 7
			testDir("x", disk),
			testDir("y", disk),
		},
		height: 20,
		cursor: 1,
	}
}

func TestColumnsSplitSections(t *testing.T) {
	s := columnTestModel()
	assert.Equal(t, []int{0, 1, 2, 3, 4}, s.columnEntries(columnLocal))
	assert.Equal(t, []int{5, 6, 7, 8, 9}, s.columnEntries(columnOther))
	// Dividers are one line at the top of a column, two elsewhere
	assert.Equal(t, 6, s.columnHeight(columnLocal))
	assert.Equal(t, 6, s.columnHeight(columnOther))
}

func TestListNavigationStaysInColumn(t *testing.T) {
	s := columnTestModel()
	s.cursor = 4
	s.ListDown()
	assert.Equal(t, 1, s.cursor, "wraps to the top of the same column")
	s.ListUp()
	assert.Equal(t, 4, s.cursor)

	s.cursor = 9
	s.ListDown()
	assert.Equal(t, 6, s.cursor)
}

func TestSwitchColumn(t *testing.T) {
	s := columnTestModel()
	s.cursor = 4
	assert.False(t, s.SwitchColumn(columnLocal), "already there")
	assert.True(t, s.SwitchColumn(columnOther))
	assert.Equal(t, 9, s.cursor, "the closest row")
	assert.True(t, s.SwitchColumn(columnLocal))
	assert.Equal(t, 4, s.cursor)

	s.directories = s.directories[:3]
	assert.False(t, s.SwitchColumn(columnOther), "no directories on the right")
	assert.Equal(t, 4, s.cursor)
}

func TestSectionAndJumpNavigation(t *testing.T) {
	s := columnTestModel()
	s.SectionDown()
	assert.Equal(t, 4, s.cursor)
	s.SectionDown()
	assert.Equal(t, 4, s.cursor, "no more sections in the column")
	s.SectionUp()
	assert.Equal(t, 1, s.cursor)
	s.SectionUp()
	assert.Equal(t, 1, s.cursor)

	// Jumping stops at the ends and skips dividers
	s.JumpDown()
	assert.Equal(t, 4, s.cursor)
	s.JumpUp()
	assert.Equal(t, 1, s.cursor)
}

func TestScrollKeepsCursorVisible(t *testing.T) {
	var dirs []directory
	for range 10 {
		dirs = append(dirs, testDir("d", utils.SidebarSectionHome))
	}
	s := Model{directories: dirs, cursor: 0}
	assert.Equal(t, 0, s.scrollTo(columnLocal, 4))
	s.cursor = 9
	assert.Equal(t, 6, s.scrollTo(columnLocal, 4))
	s.cursor = 7
	assert.Equal(t, 6, s.scrollTo(columnLocal, 4))
	s.cursor = 2
	assert.Equal(t, 2, s.scrollTo(columnLocal, 4))
}
