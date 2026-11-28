package sidebar

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/yorukot/superfile/src/pkg/utils"
)

func TestAssignShortcuts(t *testing.T) {
	pinned := func(name string) directory {
		return directory{Name: name, Section: utils.SidebarSectionPinned}
	}
	dirs := []directory{
		{Name: "Home", Section: utils.SidebarSectionHome},
		pinned("Work"), pinned("wiki"), pinned("!!"), pinned("Music"), pinned("m"),
	}
	assignShortcuts(dirs)

	assert.Empty(t, dirs[0].Shortcut)
	assert.Equal(t, "w", dirs[1].Shortcut)
	// "w" is taken, the next letters are "i"
	assert.Equal(t, "i", dirs[2].Shortcut)
	// No usable letters, the first free key of 1-9, a-z
	assert.Equal(t, "1", dirs[3].Shortcut)
	assert.Equal(t, "m", dirs[4].Shortcut)
	// "m" is taken and there are no other letters
	assert.Equal(t, "2", dirs[5].Shortcut)
}
