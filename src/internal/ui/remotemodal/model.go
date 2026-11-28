// Package remotemodal is the dialog used to connect to a remote host over SSH.
// Passwords are only kept in the input while typing, and in a command closure while connecting.
package remotemodal

import (
	"errors"
	"os/user"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/yorukot/superfile/src/internal/common"
	"github.com/yorukot/superfile/src/internal/remote"
)

type step int

const (
	stepForm step = iota
	stepConnecting
	stepPassword
	stepTrust
)

const (
	fieldUser = iota
	fieldServer
	fieldPort
	fieldCount
)

const (
	defaultPort = "22"
	modalHeight = 12
)

// ResultMsg reports the outcome of a connection attempt
type ResultMsg struct {
	Host remote.Host
	Err  error
	// Path is the location to open, resolved off the UI thread
	Path string
}

type Model struct {
	open     bool
	step     step
	inputs   [fieldCount]textinput.Model
	focus    int
	sel      common.InputSelection
	password textinput.Model
	err      string
	host     remote.Host
	unknown  *remote.UnknownHostError
	// Path to open on the remote host. Empty means the home directory of the user
	Target string
	Width  int
}

func newInput(placeholder string) textinput.Model {
	t := common.GeneratePromptTextInput()
	t.Placeholder = placeholder
	return t
}

func (m *Model) IsOpen() bool { return m.open }

func (m *Model) Close() {
	m.open = false
	m.password.SetValue("")
}

// Open shows the form. host and target prefill the fields, which can be empty.
func (m *Model) Open(host remote.Host, target string) {
	m.open = true
	m.step = stepForm
	m.err = ""
	m.Target = target
	m.Width = common.ModalWidth
	m.inputs[fieldUser] = newInput("user")
	m.inputs[fieldServer] = newInput("server")
	m.inputs[fieldPort] = newInput(defaultPort)
	if host.User == "" {
		if u, err := user.Current(); err == nil {
			host.User = u.Username
		}
	}
	m.inputs[fieldUser].SetValue(host.User)
	m.inputs[fieldServer].SetValue(host.Addr)
	if host.Port != 0 {
		m.inputs[fieldPort].SetValue(strconv.Itoa(host.Port))
	} else {
		m.inputs[fieldPort].SetValue(defaultPort)
	}
	m.focus = fieldServer
	if host.Addr != "" {
		m.focus = fieldUser
	}
	m.syncFocus()
}

func (m *Model) syncFocus() {
	for i := range m.inputs {
		if i == m.focus {
			m.inputs[i].Focus()
			m.sel.SelectAll(&m.inputs[i])
		} else {
			m.inputs[i].Blur()
		}
	}
}

func (m *Model) readHost() (remote.Host, error) {
	h := remote.Host{
		User: strings.TrimSpace(m.inputs[fieldUser].Value()),
		Addr: strings.TrimSpace(m.inputs[fieldServer].Value()),
		Port: 22, //nolint:mnd // default ssh port
	}
	if h.Addr == "" {
		return h, errors.New("server is required")
	}
	if h.User == "" {
		return h, errors.New("user is required")
	}
	if p := strings.TrimSpace(m.inputs[fieldPort].Value()); p != "" {
		port, err := strconv.Atoi(p)
		if err != nil || port < 1 || port > 65535 {
			return h, errors.New("invalid port")
		}
		h.Port = port
	}
	return h, nil
}

func (m *Model) connect(password string) tea.Cmd {
	m.step = stepConnecting
	m.err = ""
	h := m.host
	target := m.Target
	return func() tea.Msg {
		res := ResultMsg{Host: h, Err: remote.Connect(h, password), Path: target}
		if res.Err == nil && res.Path == "" {
			res.Path, res.Err = remote.Home(h)
		}
		return res
	}
}

// HandleKey processes a key press. It returns a command when a connection has to be made.
func (m *Model) HandleKey(msg tea.KeyPressMsg) tea.Cmd {
	key := msg.String()
	switch m.step { //nolint:exhaustive // others use default
	case stepConnecting:
		if key == "esc" || isCancel(key) { //nolint:goconst // key name literal
			// The attempt itself cannot be interrupted, its result is ignored
			m.Close()
		}
		return nil
	case stepTrust:
		return m.trustKey(key)
	case stepPassword:
		return m.passwordKey(msg, key)
	default:
		return m.formKey(msg, key)
	}
}

func isCancel(key string) bool {
	for _, k := range common.Hotkeys.CancelTyping {
		if k == key {
			return true
		}
	}
	return false
}

func isConfirm(key string) bool {
	for _, k := range common.Hotkeys.ConfirmTyping {
		if k == key {
			return true
		}
	}
	return false
}

func (m *Model) formKey(msg tea.KeyPressMsg, key string) tea.Cmd {
	switch {
	case isCancel(key) || key == "esc":
		m.Close()
	case key == "tab" || key == "down":
		m.focus = (m.focus + 1) % fieldCount
		m.syncFocus()
	case key == "shift+tab" || key == "up":
		m.focus = (m.focus + fieldCount - 1) % fieldCount
		m.syncFocus()
	case isConfirm(key):
		h, err := m.readHost()
		if err != nil {
			m.err = err.Error()
			return nil
		}
		m.host = h
		return m.connect("")
	default:
		var cmd tea.Cmd
		if m.sel.HandleKey(&m.inputs[m.focus], msg) {
			return nil
		}
		m.inputs[m.focus], cmd = common.UpdateTextInput(m.inputs[m.focus], msg)
		return cmd
	}
	return nil
}

func (m *Model) passwordKey(msg tea.KeyPressMsg, key string) tea.Cmd {
	switch {
	case isCancel(key) || key == "esc":
		m.Close()
	case isConfirm(key):
		pw := m.password.Value()
		m.password.SetValue("")
		return m.connect(pw)
	default:
		var cmd tea.Cmd
		m.password, cmd = common.UpdateTextInput(m.password, msg)
		return cmd
	}
	return nil
}

func (m *Model) trustKey(key string) tea.Cmd {
	switch {
	case key == "y" || key == "Y" || isConfirm(key):
		if err := remote.TrustHost(m.unknown); err != nil {
			m.err = err.Error()
			m.step = stepForm
			return nil
		}
		return m.connect("")
	case key == "n" || key == "N" || key == "esc" || isCancel(key):
		m.step = stepForm
	}
	return nil
}

// HandleResult applies the result of a connection attempt. It returns true when connected
// and the dialog has been closed.
func (m *Model) HandleResult(msg ResultMsg) bool {
	if !m.open || m.step != stepConnecting || msg.Host != m.host {
		return false
	}
	var unknown *remote.UnknownHostError
	switch {
	case msg.Err == nil:
		m.Close()
		return true
	case errors.As(msg.Err, &unknown):
		m.unknown = unknown
		m.step = stepTrust
	case errors.Is(msg.Err, remote.ErrPasswordRequired):
		m.password = common.GeneratePromptTextInput()
		m.password.EchoMode = textinput.EchoPassword
		m.password.Placeholder = "password"
		m.password.Focus()
		m.step = stepPassword
	default:
		m.err = msg.Err.Error()
		m.step = stepForm
	}
	return false
}

// Host returns the host that was connected to
func (m *Model) Host() remote.Host { return m.host }

func (m *Model) Render() string {
	var sb strings.Builder
	title := "Connect to a remote host (SSH)"
	sb.WriteString(common.ModalTitleStyle.Render(" "+title) + "\n\n")
	switch m.step {
	case stepForm:
		labels := [fieldCount]string{"User   ", "Server ", "Port   "}
		for i := range m.inputs {
			label := " " + labels[i] + ": "
			view := common.RenderModalInput(&m.inputs[i], i == m.focus, &m.sel, m.inputWidth(label))
			sb.WriteString(common.ModalStyle.Render(label) + view + "\n")
		}
		sb.WriteString("\n" + common.ModalStyle.Render(" Default ssh keys and ssh-agent are tried first,") + "\n")
		sb.WriteString(common.ModalStyle.Render(" otherwise the password is asked (never saved).") + "\n")
	case stepConnecting:
		sb.WriteString(common.ModalStyle.Render(" Connecting to "+m.host.String()+" ...") + "\n")
		sb.WriteString("\n" + common.ModalStyle.Render(" (esc) to cancel") + "\n")
	case stepPassword:
		sb.WriteString(common.ModalStyle.Render(" Password for "+m.host.String()+":") + "\n\n")
		sb.WriteString(common.ModalStyle.Render(" ") +
			common.RenderModalInput(&m.password, true, &common.InputSelection{}, m.inputWidth(" ")) + "\n")
	case stepTrust:
		sb.WriteString(common.ModalStyle.Render(" The authenticity of "+m.unknown.Hostname+" is unknown.") + "\n")
		sb.WriteString(common.ModalStyle.Render(" Fingerprint: "+m.unknown.Fingerprint) + "\n\n")
		sb.WriteString(common.ModalStyle.Render(" Trust it and add to known_hosts? (y/n)") + "\n")
	}
	if m.err != "" {
		sb.WriteString("\n" + common.ProcessErrorStyle.Render(" "+m.err))
	}
	// Every line fills the modal, which would center its content otherwise
	lines := strings.Split(sb.String(), "\n")
	for i := range lines {
		lines[i] = common.ModalStyle.Width(m.Width - common.BorderPadding).Render(lines[i])
	}
	return common.ModalBorderStyle(modalHeight, m.Width).Render(strings.Join(lines, "\n"))
}

// inputWidth is what is left of the line after the label, the inputs use all of it
func (m *Model) inputWidth(label string) int {
	return max(m.Width-common.BorderPadding-lipgloss.Width(label)-1, 1)
}

// GetWidth returns the width of the rendered modal, including the border
func (m *Model) GetWidth() int { return m.Width + common.BorderPadding }

// GetHeight returns the height of the rendered modal, including the border
func (m *Model) GetHeight() int { return modalHeight + common.BorderPadding }
