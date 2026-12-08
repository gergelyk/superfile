package filepanel

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRestoreAnchor(t *testing.T) {
	elems := func(names ...string) []Element {
		res := make([]Element, len(names))
		for i, n := range names {
			res[i] = Element{Name: n, Location: "/.spf-ssh/u@h:22/" + n}
		}
		return res
	}
	m := testModel(4, 2, 10, BrowserMode, elems("a", "b", "c", "d", "e", "f", "g"))
	m.Location = "/.spf-ssh/u@h:22/"
	a := m.captureAnchor()
	assert.NotNil(t, a)

	// Items inserted above the cursor item
	m.element = elems("x", "y", "a", "b", "c", "d", "e", "f", "g")
	m.restoreAnchor(a)
	assert.Equal(t, 6, m.cursor)
	assert.Equal(t, 4, m.renderIndex)

	// The item is gone, the cursor keeps its index
	m.element = elems("a", "b", "c")
	m.restoreAnchor(a)
	assert.Equal(t, 2, m.cursor)
}
