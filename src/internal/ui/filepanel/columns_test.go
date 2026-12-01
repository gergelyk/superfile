package filepanel

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestTruncateWords(t *testing.T) {
	assert.Equal(t, "short", truncateWords("short", 10))
	assert.Equal(t, "ELF 64-bit...", truncateWords("ELF 64-bit LSB (executable)...", 15))
	assert.Equal(t, "ELF (pie...", truncateWords("ELF (pie executable) x", 13))
	assert.Equal(t, "Supercalifragilistic word", truncateWords("Supercalifragilistic word", 10))
}
