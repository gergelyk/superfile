package prompt

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/yorukot/superfile/src/pkg/utils"

	"github.com/yorukot/superfile/src/config/icon"
	"github.com/yorukot/superfile/src/internal/common"
)

// Initialize the globals we need for testing
func initGlobals() {
	// Updating globals for test is not a good idea and can lead to all sorts of issue
	// When multiple tests depend on same global variable and want different values
	// Since this is config that would likely stay same, maybe this is okay.
	// Also, this is done in main model's test too.
	// We need to find a better way to do this
	err := common.PopulateGlobalConfigs()
	if err != nil {
		fmt.Printf("error while populating config, err : %v", err)
		os.Exit(1)
	}
}

func TestMain(m *testing.M) {
	for env, val := range testEnvValues {
		err := os.Setenv(env, val)
		if err != nil {
			fmt.Printf("Could not set env variables, error : %v", err)
			os.Exit(1)
		}
	}
	flag.Parse()
	if testing.Verbose() {
		utils.SetRootLoggerToStdout(true)
	} else {
		utils.SetRootLoggerToDiscarded()
	}

	initGlobals()
	m.Run()
}

func defaultTestModel() Model {
	return GenerateModel(true, defaultTestMaxHeight, defaultTestWidth)
}

func TestModel_HandleUpdate(t *testing.T) {
	// We don't test getPromptAction here. It is a separate test
	t.Run("Handle update called on closed Model", func(t *testing.T) {
		m := defaultTestModel()
		action, _ := m.HandleUpdate(utils.TeaRuneKeyMsg("x"), defaultTestCwd)
		assert.Empty(t, m.textInput.Value())
		assert.True(t, m.validate())
		assert.False(t, m.IsOpen())
		assert.Equal(t, common.NoAction{}, action)
	})

	t.Run("Pressing confirm on empty input", func(t *testing.T) {
		actualTest := func(closeOnSuccess bool, openAfterEnter bool) {
			m := GenerateModel(closeOnSuccess, defaultTestMaxHeight, defaultTestWidth)
			m.Open()
			assert.True(t, m.IsOpen())

			action, _ := m.HandleUpdate(tea.KeyPressMsg{Code: tea.KeyEnter}, defaultTestCwd)
			assert.Equal(t, openAfterEnter, m.IsOpen())
			assert.Equal(t, common.NoAction{}, action)
			assert.Empty(t, m.resultMsg)
			assert.True(t, m.LastActionSucceeded())
			assert.True(t, m.validate())
		}

		actualTest(true, false)
		actualTest(false, true)
	})

	t.Run("Validate Prompt Actions", func(t *testing.T) {
		m := defaultTestModel()
		m.Open()

		action, _ := m.HandleUpdate(utils.TeaRuneKeyMsg(SplitCommand), defaultTestCwd)
		assert.Equal(t, common.NoAction{}, action)

		action, _ = m.HandleUpdate(tea.KeyPressMsg{Code: tea.KeyEnter}, defaultTestCwd)
		assert.Equal(t, common.SplitPanelAction{}, action)

		_, _ = m.HandleUpdate(utils.TeaRuneKeyMsg("bad_command"), defaultTestCwd)
		action, _ = m.HandleUpdate(tea.KeyPressMsg{Code: tea.KeyEnter}, defaultTestCwd)
		assert.Equal(t, common.NoAction{}, action)
		assert.False(t, m.LastActionSucceeded())
		assert.NotEmpty(t, m.resultMsg)
	})

	t.Run("Validate Cancel typing", func(t *testing.T) {
		m := defaultTestModel()

		actualTest := func(closeKey tea.KeyPressMsg, shouldBeOpen bool) {
			m.Open()
			_, _ = m.HandleUpdate(utils.TeaRuneKeyMsg("xyz"), defaultTestCwd)
			action, _ := m.HandleUpdate(closeKey, defaultTestCwd)
			assert.Equal(t, common.NoAction{}, action)
			assert.Equal(t, shouldBeOpen, m.IsOpen())
		}

		actualTest(tea.KeyPressMsg{Code: tea.KeyEscape}, false)
		actualTest(tea.KeyPressMsg{Code: 'd', Mod: tea.ModCtrl}, true)
	})

	t.Run("Validate Cursor Blink update", func(t *testing.T) {
		m := defaultTestModel()
		m.Open()
		m.textInput.SetValue("abc")

		styles := m.textInput.Styles()
		styles.Cursor.Blink = true
		styles.Cursor.BlinkSpeed = time.Nanosecond
		m.textInput.SetStyles(styles)

		initialRender := m.textInput.View()

		action, cmd := m.HandleUpdate(textinput.Blink(), defaultTestCwd)
		assert.Equal(t, common.NoAction{}, action)
		assert.True(t, m.IsOpen())
		assert.Equal(t, "abc", m.textInput.Value())
		require.NotNil(t, cmd)
		assert.Equal(t, initialRender, m.textInput.View())

		action, cmd = m.HandleUpdate(cmd(), defaultTestCwd)
		assert.Equal(t, common.NoAction{}, action)
		assert.True(t, m.IsOpen())
		assert.Equal(t, "abc", m.textInput.Value())
		require.NotNil(t, cmd)

		blinkedRender := m.textInput.View()
		assert.NotEqual(t, initialRender, blinkedRender)
		action, _ = m.HandleUpdate(cmd(), defaultTestCwd)
		assert.Equal(t, common.NoAction{}, action)
		assert.True(t, m.IsOpen())
		assert.Equal(t, "abc", m.textInput.Value())
		assert.Equal(t, initialRender, m.textInput.View())
	})
}

func TestModel_HandleResults(t *testing.T) {
	t.Run("Verify SPF results update", func(t *testing.T) {
		m := GenerateModel(false, defaultTestMaxHeight, defaultTestWidth)
		m.Open()
		msg := "Test message"
		m.HandleSPFActionResults(true, msg)

		assert.True(t, m.LastActionSucceeded())
		assert.Equal(t, msg, m.resultMsg)
		assert.True(t, m.IsOpen())

		m.closeOnSuccess = true
		// Validate close happens when closeOnSuccess is true
		m.HandleSPFActionResults(true, "")
		assert.False(t, m.IsOpen())
	})
}

func TestModel_Render(t *testing.T) {
	// Test
	// 1 - Default view with shell mode and spf prompt mode
	// 2 - User input
	// 3 - User input, that is truncated due to being too large
	// 4 - User input with special characters, emojies, etc.
	// 5 - Prompt mode suggestion with these prefixes
	//   - "cd"
	//   - "c"
	//   - "open <PATH>"
	//   - "open <PATH> <Extra arg>"
	//   - "non_existent_command"

	// 6 - Model with result message (Without is tested above)
	// 7 - Color of result message green on success, red on failure
	// This one is hard, and we will likely not do it soon.
	// Needs global style variables

	// Challenges - needs border config strings for render test
	t.Run("Basic Render Checks", func(t *testing.T) {
		m := GenerateModel(true, 10, 40)
		res := ansi.Strip(m.Render())
		exp := "" +
			"╭─┤ " + icon.Terminal + " superfile Prompt (SPF Mode) ├────╮\n" +
			// 23--------4------------56789012345678901234567890123456789
			"│ >                                    │\n" +
			"├──────────────────────────────────────┤\n" +
			"│ 'open <PATH>' - Open a new panel at a│\n" +
			"│ 'split' - Open a new panel at the cur│\n" +
			"│ 'cd <PATH>' - Change directory of cur│\n" +
			"╰──────────────────────────────────────╯"
		assert.Equal(t, exp, res)
	})

	t.Run("Test User Input", func(t *testing.T) {
		execute := func(input string, expected string) {
			// Changing this will need test adjustments
			width := 10
			m := GenerateModel(true, 10, width)
			m.Open()
			m.textInput.SetValue(input)
			styles := m.textInput.Styles()
			styles.Cursor.Blink = false
			m.textInput.SetStyles(styles)
			res := ansi.Strip(m.Render())
			inputLine := strings.Split(res, "\n")[1]
			require.Equal(t, width, ansi.StringWidth(inputLine))
			// | > xxxx |
			// 0123456789
			content := strings.TrimPrefix(inputLine, "│ > ")
			content = strings.TrimSuffix(content, " │")

			assert.Equal(t, expected, content)
		}
		execute("abc", "abc ")
		execute("0123456789", "6789")
		execute("✅1✅2", "1✅2")
		execute("✅1✅2✅", "2✅ ")
	})

	t.Run("Result Message", func(t *testing.T) {
		m := GenerateModel(false, 10, 50)
		m.HandleSPFActionResults(true, "Done")
		res := ansi.Strip(m.Render())
		exp := "" +
			"╭─┤ " + icon.Terminal + " superfile Prompt (SPF Mode) ├──────────────╮\n" +
			// 23--------4------------567890123456789012345678901234567890123456789
			"│ >                                              │\n" +
			"├────────────────────────────────────────────────┤\n" +
			"│ 'open <PATH>' - Open a new panel at a specified│\n" +
			"│ 'split' - Open a new panel at the current file │\n" +
			"│ 'cd <PATH>' - Change directory of current panel│\n" +
			"├────────────────────────────────────────────────┤\n" +
			"│ Success : Done                                 │\n" +
			"╰────────────────────────────────────────────────╯"
		assert.Equal(t, exp, res)
		m.HandleSPFActionResults(false, "Failed")
		res = ansi.Strip(m.Render())
		assert.Contains(t, res, "│ Error : Failed")
	})
	var openCmdSuggestion string
	var splitCmdSuggestion string
	var cdCmdSuggestion string
	for _, cmd := range defaultCommandSlice() {
		curSuggestion := "'" + cmd.usage + "' - " + cmd.description

		switch cmd.command {
		case OpenCommand:
			openCmdSuggestion = curSuggestion
		case SplitCommand:
			splitCmdSuggestion = curSuggestion
		case CdCommand:
			cdCmdSuggestion = curSuggestion
		default:
			assert.Fail(t, "Unknow command")
		}
	}

	testdataSuggestions := []struct {
		name                string
		textInput           string
		expectedSuggestions []string
	}{
		{
			name:      "No Input",
			textInput: "",
			expectedSuggestions: []string{
				openCmdSuggestion,
				splitCmdSuggestion,
				cdCmdSuggestion,
			},
		},
		{
			name:      "Command without args",
			textInput: "cd",
			expectedSuggestions: []string{
				cdCmdSuggestion,
			},
		},
		{
			name:      "Incomplete Command",
			textInput: "c",
			expectedSuggestions: []string{
				cdCmdSuggestion,
			},
		},
		{
			name:      "Command with args",
			textInput: "open /abc",
			expectedSuggestions: []string{
				openCmdSuggestion,
			},
		},
		{
			name:      "Command with extra args",
			textInput: "open /abc /abc",
			expectedSuggestions: []string{
				openCmdSuggestion,
			},
		},
		{
			name:                "Invalid command",
			textInput:           "non_existent_command",
			expectedSuggestions: []string{},
		},
	}

	for _, tt := range testdataSuggestions {
		t.Run(tt.name, func(t *testing.T) {
			m := DefaultModel(defaultTestMaxHeight, defaultTestWidth)
			m.Open()
			m.textInput.SetValue(tt.textInput)
			res := ansi.Strip(m.Render())
			resLines := strings.Split(res, "\n")
			if len(tt.expectedSuggestions) == 0 {
				require.Len(t, resLines, 3)
				return
			}

			require.Len(t, resLines, 4+len(tt.expectedSuggestions))
			suggestionLines := resLines[3 : len(resLines)-1]
			require.Len(t, suggestionLines, len(tt.expectedSuggestions))

			for i := range tt.expectedSuggestions {
				exp := tt.expectedSuggestions[i]
				actualLine := suggestionLines[i]
				actualLine = strings.TrimPrefix(actualLine, "│ ")
				actualLine = strings.TrimSuffix(actualLine, "│")
				actualLine = strings.TrimSpace(actualLine)
				assert.Equal(t, exp, actualLine)
			}
		})
	}
}
