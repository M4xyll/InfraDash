package tui

import (
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/infradash/infradash/internal/installer/session"
	"github.com/infradash/infradash/internal/installer/steps"
)

type fieldKind int

const (
	fieldServer fieldKind = iota
	fieldToken
	fieldName
	fieldDocker
	fieldProxmox
)

const formLabelWidth = 18

// formState is the configuration screen: three text inputs and two toggles,
// pre-filled from flags and detection, validated inline.
type formState struct {
	server, token, name textinput.Model
	docker, proxmox     bool
	dockerAvail         bool
	proxmoxAvail        bool
	needToken           bool
	reveal              bool
	insecureHTTP        bool
	fields              []fieldKind
	focus               int
	errs                map[fieldKind]string
	touched             map[fieldKind]bool
}

func newForm(sess *session.Session, t theme) formState {
	o := sess.Options
	f := formState{
		dockerAvail:  sess.Env.Docker.Socket,
		proxmoxAvail: sess.Env.Proxmox.Detected,
		needToken:    sess.NeedsToken(),
		insecureHTTP: o.InsecureHTTP,
		errs:         map[fieldKind]string{},
		touched:      map[fieldKind]bool{},
	}
	f.server = newInput(t, "https://dash.example.com", sess.DefaultServerURL())
	f.token = newInput(t, "ide_…", o.Token.Reveal())
	f.token.EchoMode = textinput.EchoPassword
	f.token.EchoCharacter = '•'
	f.token.CharLimit = 64
	f.name = newInput(t, sess.Env.Hostname+"  (hostname)", o.Name)
	f.name.CharLimit = steps.MaxNameLength

	f.docker = o.Docker == steps.ChoiceYes
	f.proxmox = o.Proxmox != steps.ChoiceNo && f.proxmoxAvail

	f.fields = []fieldKind{fieldServer}
	if f.needToken {
		f.fields = append(f.fields, fieldToken)
	}
	f.fields = append(f.fields, fieldName)
	if f.dockerAvail {
		f.fields = append(f.fields, fieldDocker)
	}
	if f.proxmoxAvail {
		f.fields = append(f.fields, fieldProxmox)
	}
	// Start on the first field that still needs an answer.
	for i, k := range f.fields {
		if (k == fieldServer && f.server.Value() == "") || (k == fieldToken && f.token.Value() == "") {
			f.focus = i
			break
		}
	}
	f.applyFocus()
	return f
}

func newInput(t theme, placeholder, value string) textinput.Model {
	in := textinput.New()
	in.Prompt = ""
	in.Placeholder = placeholder
	in.SetValue(value)
	in.CursorEnd()
	st := textinput.DefaultStyles(t.dark)
	st.Focused.Text = lipgloss.NewStyle().Foreground(t.text)
	st.Blurred.Text = lipgloss.NewStyle().Foreground(t.muted)
	st.Focused.Placeholder = lipgloss.NewStyle().Foreground(t.subtle)
	st.Blurred.Placeholder = lipgloss.NewStyle().Foreground(t.faint)
	st.Cursor.Color = t.gradient[1]
	st.Cursor.Blink = false // a static cursor: no timer while idle
	in.SetStyles(st)
	return in
}

func (f *formState) focused() fieldKind {
	if f.focus < 0 || f.focus >= len(f.fields) {
		return fieldServer
	}
	return f.fields[f.focus]
}

func (f *formState) input(k fieldKind) *textinput.Model {
	switch k {
	case fieldServer:
		return &f.server
	case fieldToken:
		return &f.token
	case fieldName:
		return &f.name
	}
	return nil
}

func (f *formState) applyFocus() {
	for _, k := range []fieldKind{fieldServer, fieldToken, fieldName} {
		in := f.input(k)
		if k == f.focused() {
			in.Focus()
		} else {
			in.Blur()
		}
	}
}

// move changes focus, validating the field being left.
func (f *formState) move(delta int) {
	f.touched[f.focused()] = true
	f.validate()
	f.focus = (f.focus + delta + len(f.fields)) % len(f.fields)
	f.applyFocus()
}

func (f *formState) setWidth(w int) {
	inW := max(10, w-formLabelWidth-4)
	f.server.SetWidth(inW)
	f.token.SetWidth(inW)
	f.name.SetWidth(inW)
}

func (f *formState) toggle() {
	switch f.focused() {
	case fieldDocker:
		f.docker = !f.docker
	case fieldProxmox:
		f.proxmox = !f.proxmox
	}
}

func (f *formState) toggleReveal() {
	f.reveal = !f.reveal
	if f.reveal {
		f.token.EchoMode = textinput.EchoNormal
	} else {
		f.token.EchoMode = textinput.EchoPassword
	}
}

// update forwards input to the focused text field.
func (f *formState) update(msg tea.Msg) tea.Cmd {
	in := f.input(f.focused())
	if in == nil {
		return nil
	}
	var cmd tea.Cmd
	*in, cmd = in.Update(msg)
	if f.touched[f.focused()] {
		f.validate()
	}
	return cmd
}

// validate refreshes errors of touched fields; it returns true when valid.
func (f *formState) validate() bool {
	f.errs = map[fieldKind]string{}
	check := func(k fieldKind, err error) {
		if err != nil && f.touched[k] {
			f.errs[k] = err.Error()
		}
	}
	check(fieldServer, steps.ValidateServerURL(f.server.Value(), f.insecureHTTP))
	if f.needToken {
		check(fieldToken, steps.ValidateEnrollToken(f.token.Value()))
	}
	check(fieldName, steps.ValidateName(f.name.Value()))
	return len(f.errs) == 0
}

// submit validates every field; it returns false and focuses the first
// invalid one when something is wrong.
func (f *formState) submit() bool {
	for _, k := range f.fields {
		f.touched[k] = true
	}
	if f.validate() {
		return true
	}
	for i, k := range f.fields {
		if f.errs[k] != "" {
			f.focus = i
			f.applyFocus()
			break
		}
	}
	return false
}

// apply writes the form values into options.
func (f *formState) apply(o steps.Options) steps.Options {
	o.ServerURL, _ = steps.NormalizeServerURL(f.server.Value())
	if f.needToken {
		o.Token = steps.Secret(strings.TrimSpace(f.token.Value()))
	}
	o.Name = strings.TrimSpace(f.name.Value())
	o.Docker = steps.ChoiceNo
	if f.dockerAvail && f.docker {
		o.Docker = steps.ChoiceYes
	}
	if f.proxmoxAvail {
		o.Proxmox = steps.ChoiceNo
		if f.proxmox {
			o.Proxmox = steps.ChoiceYes
		}
	}
	return o
}

func (m *Model) formView(width int) string {
	t := m.theme
	f := &m.form
	lines := []string{t.title.Render("Configure the agent"), t.mutedS.Render("Pre-filled from your command line and this host. Everything stays editable."), ""}
	for i, k := range f.fields {
		lines = append(lines, m.fieldLine(k, i == f.focus, width))
		if msg := f.errs[k]; msg != "" {
			lines = append(lines, strings.Repeat(" ", formLabelWidth+2)+t.dangerS.Render("✗ "+msg))
		}
		if k == fieldDocker && f.docker {
			lines = append(lines, strings.Repeat(" ", formLabelWidth+2)+t.warningS.Render("! root-equivalent: the agent could control every container"))
		}
	}
	if !f.needToken {
		lines = append(lines, "", t.subtleS.Render("This host is already enrolled: the existing enrollment is kept (use --reenroll to replace it)."))
	}
	if !f.dockerAvail {
		lines = append(lines, m.staticField("Docker", "not detected"))
	}
	if !f.proxmoxAvail {
		lines = append(lines, m.staticField("Proxmox VE", "not detected"))
	}
	return strings.Join(lines, "\n")
}

func (m *Model) fieldLine(k fieldKind, focused bool, width int) string {
	t := m.theme
	f := &m.form
	names := map[fieldKind]string{fieldServer: "Server URL", fieldToken: "Enrollment token", fieldName: "Display name",
		fieldDocker: "Docker access", fieldProxmox: "Proxmox VE"}
	pointer, labelStyle := "  ", lipgloss.NewStyle().Foreground(t.muted)
	if focused {
		pointer, labelStyle = t.accentS.Render("▌ "), lipgloss.NewStyle().Foreground(t.text).Bold(true)
	}
	label := labelStyle.Width(formLabelWidth).Render(names[k])
	var value string
	switch k {
	case fieldDocker:
		value = m.toggleView(f.docker, "granted", "not granted")
	case fieldProxmox:
		value = m.toggleView(f.proxmox, "read-only API token", "disabled") + "  " + t.badge.Render("DETECTED")
	default:
		value = f.input(k).View()
		if k == fieldToken && focused {
			hint := "ctrl+r reveal"
			if f.reveal {
				hint = "ctrl+r hide"
			}
			value += "  " + t.subtleS.Render(hint)
		}
	}
	return truncate(pointer+label+value, width)
}

func (m *Model) toggleView(on bool, onText, offText string) string {
	t := m.theme
	if on {
		return t.successS.Render("● on ") + t.mutedS.Render(" "+onText)
	}
	return lipgloss.NewStyle().Foreground(t.subtle).Render("○ off") + t.subtleS.Render(" "+offText)
}

func (m *Model) staticField(label, value string) string {
	t := m.theme
	return "  " + lipgloss.NewStyle().Foreground(t.faint).Width(formLabelWidth).Render(label) + lipgloss.NewStyle().Foreground(t.faint).Render(value)
}
