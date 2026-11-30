package internal

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParsePanelNumberKey(t *testing.T) {
	tests := []struct {
		key    string
		digit  int
		action panelKeyAction
		ok     bool
	}{
		{"3", 3, panelGo, true},
		{"0", 0, panelGo, true},
		{"#", 3, panelMove, true},
		{")", 0, panelMove, true},
		{"shift+4", 4, panelMove, true},
		{"ctrl+7", 0, panelGo, false},
		{"a", 0, panelGo, false},
		{"ctrl+a", 0, panelGo, false},
		{"ctrl+10", 0, panelGo, false},
	}
	for _, tt := range tests {
		digit, action, ok := parsePanelNumberKey(tt.key)
		assert.Equal(t, tt.ok, ok, tt.key)
		if ok {
			assert.Equal(t, tt.digit, digit, tt.key)
			assert.Equal(t, tt.action, action, tt.key)
		}
	}
}
