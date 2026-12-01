package prompt

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/yorukot/superfile/src/internal/common"
)

func TestModel_getPromptAction(t *testing.T) {
	// Notes of Things we tested
	// About Tokenization failure. Don't test all failures,
	// it will be in tokenize_test.go

	testdata := []struct {
		name           string
		text           string
		expectecAction common.ModelAction
		expectedErr    bool
		expectedErrMsg string
	}{
		{
			name:           "No Action",
			text:           "",
			expectecAction: common.NoAction{},
			expectedErr:    false,
			expectedErrMsg: "",
		},
		{
			name:           "Tokenization failure",
			text:           "cd ${sdfdsf", // Missing "}"
			expectecAction: common.NoAction{},
			expectedErr:    true,
			expectedErrMsg: tokenizationError + " : " + curlyBracketMatchError().Error(),
		},
		{
			name:           "Split with extra arguments",
			text:           SplitCommand + " xyz",
			expectecAction: common.NoAction{},
			expectedErr:    true,
			expectedErrMsg: splitCommandArgError,
		},
		{
			name:           "cd with 0 arguments",
			text:           CdCommand,
			expectecAction: common.NoAction{},
			expectedErr:    true,
			expectedErrMsg: "cd command needs exactly one argument, received 0",
		},
		{
			name:           "Invalid command",
			text:           "abcd",
			expectecAction: common.NoAction{},
			expectedErr:    true,
			expectedErrMsg: "Invalid spf command : abcd",
		},
		{
			name:           "Correct split command",
			text:           SplitCommand,
			expectecAction: common.SplitPanelAction{},
			expectedErr:    false,
			expectedErrMsg: "",
		},
		{
			name:           "Correct cd command",
			text:           CdCommand + " /abc",
			expectecAction: common.CDCurrentPanelAction{Location: "/abc"},
			expectedErr:    false,
			expectedErrMsg: "",
		},
		{
			name:           "Correct open command",
			text:           OpenCommand + " /abc",
			expectecAction: common.OpenPanelAction{Location: "/abc"},
			expectedErr:    false,
			expectedErrMsg: "",
		},
		{
			name:           "open with three arguments",
			text:           OpenCommand + " /abc /xyz",
			expectecAction: common.NoAction{},
			expectedErr:    true,
			expectedErrMsg: "open command needs exactly one argument, received 2",
		},
	}

	for _, tt := range testdata {
		t.Run(tt.name, func(t *testing.T) {
			action, err := getPromptAction(tt.text, "/")
			if err != nil {
				assert.True(t, tt.expectedErr)
				//nolint: errorlint // We don't expect a wrapped error here, so using type assertion
				cmdErr, ok := err.(invalidCmdError)
				assert.True(t, ok)
				if tt.expectedErrMsg != "" {
					assert.Equal(t, tt.expectedErrMsg, cmdErr.uiMessage())
				}
			}

			assert.Equal(t, tt.expectecAction, action)
		})
	}
}

func Test_getFirstToken(t *testing.T) {
	t.Run("Basic test", func(t *testing.T) {
		assert.Equal(t, "abc", getFirstToken("abc"))
		assert.Equal(t, "abc", getFirstToken("abc a b c"))
		assert.Equal(t, "abc", getFirstToken("abc "))
		assert.Equal(t, "abc", getFirstToken("  abc "))
		assert.Equal(t, "abc\n\ta", getFirstToken("abc\n\ta"))
	})
}
