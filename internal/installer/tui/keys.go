package tui

import (
	"charm.land/bubbles/v2/key"

	"github.com/infradash/infradash/internal/installer/steps"
)

// keyMap lists every binding; screens expose the relevant subset to help.
type keyMap struct {
	Continue key.Binding
	Install  key.Binding
	Back     key.Binding
	Quit     key.Binding
	Up       key.Binding
	Down     key.Binding
	Next     key.Binding
	Prev     key.Binding
	Toggle   key.Binding
	Reveal   key.Binding
	Logs     key.Binding
	Retry    key.Binding
	Edit     key.Binding
	Recheck  key.Binding
	Cancel   key.Binding
	Exit     key.Binding
}

func defaultKeys() keyMap {
	return keyMap{
		Continue: key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "continue")),
		Install:  key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "install")),
		Back:     key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "back")),
		Quit:     key.NewBinding(key.WithKeys("q", "ctrl+c"), key.WithHelp("q", "quit")),
		Up:       key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("↑/↓", "select")),
		Down:     key.NewBinding(key.WithKeys("down", "j")),
		Next:     key.NewBinding(key.WithKeys("tab", "down"), key.WithHelp("tab", "next field")),
		Prev:     key.NewBinding(key.WithKeys("shift+tab", "up"), key.WithHelp("shift+tab", "previous")),
		Toggle:   key.NewBinding(key.WithKeys("space", " "), key.WithHelp("space", "toggle")),
		Reveal:   key.NewBinding(key.WithKeys("ctrl+r"), key.WithHelp("ctrl+r", "reveal token")),
		Logs:     key.NewBinding(key.WithKeys("l"), key.WithHelp("l", "logs")),
		Retry:    key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "retry")),
		Edit:     key.NewBinding(key.WithKeys("e"), key.WithHelp("e", "edit settings")),
		Recheck:  key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "re-check")),
		Cancel:   key.NewBinding(key.WithKeys("ctrl+c"), key.WithHelp("ctrl+c", "cancel")),
		Exit:     key.NewBinding(key.WithKeys("enter", "q", "esc"), key.WithHelp("enter", "exit")),
	}
}

// bindings adapts a list of bindings to help.KeyMap.
type bindings []key.Binding

// ShortHelp implements help.KeyMap.
func (b bindings) ShortHelp() []key.Binding { return b }

// FullHelp implements help.KeyMap.
func (b bindings) FullHelp() [][]key.Binding { return [][]key.Binding{b} }

// helpFor returns the bindings shown under the current screen.
func (m *Model) helpFor() bindings {
	k := m.keys
	switch m.screen {
	case screenWelcome:
		return bindings{k.Continue, k.Quit}
	case screenChecks:
		if m.checks.canContinue() {
			return bindings{k.Continue, k.Up, k.Recheck, k.Back, k.Quit}
		}
		return bindings{k.Up, k.Recheck, k.Back, k.Quit}
	case screenConfigure:
		b := bindings{k.Continue, k.Next, k.Prev}
		if m.form.focused() == fieldDocker || m.form.focused() == fieldProxmox {
			b = append(b, k.Toggle)
		}
		if m.form.needToken {
			b = append(b, k.Reveal)
		}
		return append(b, k.Back)
	case screenReview:
		return bindings{m.confirmBinding(), k.Back, k.Quit}
	case screenInstall:
		return bindings{k.Logs, k.Cancel}
	case screenDone:
		if m.done.err != nil {
			b := bindings{k.Retry}
			if m.opts.Mode() == steps.ModeInstall {
				b = append(b, k.Edit)
			}
			return append(b, k.Logs, k.Quit)
		}
		return bindings{k.Exit}
	}
	return nil
}

func (m *Model) confirmBinding() key.Binding {
	b := m.keys.Install
	if m.opts.Mode() != steps.ModeInstall {
		b.SetHelp("enter", "uninstall")
	}
	return b
}
