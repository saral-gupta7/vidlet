package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/saral-gupta7/vidlet/internal/config"
)

type themePicker struct {
	names    []string
	cursor   int
	original string
}

func (m *Model) openPicker() {
	names := ThemeNames()
	p := &themePicker{names: names, original: m.theme.Name}
	for i, n := range names {
		if n == m.theme.Name {
			p.cursor = i
		}
	}
	m.picker = p
}

func (m *Model) updatePicker(msg tea.Msg) tea.Cmd {
	p := m.picker
	pick := func(i int) {
		p.cursor = clamp(i, 0, len(p.names)-1)
		m.setTheme(p.names[p.cursor]) // live preview
	}
	commit := func() tea.Cmd {
		m.picker = nil
		name := m.theme.Name
		if err := config.SaveSettings(func(s *config.Settings) { s.Theme = name }); err != nil {
			return toastErr(err)
		}
		return toast(toastSuccess, "Theme set to "+name)
	}
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch msg.String() {
		case "up", "k", "shift+tab":
			pick(p.cursor - 1)
		case "down", "j", "tab", "T", "ctrl+t":
			pick((p.cursor + 1) % len(p.names))
		case "enter", "space":
			return commit()
		case "esc", "q":
			m.setTheme(p.original)
			m.picker = nil
		case "ctrl+c":
			return m.quit()
		}
	case tea.MouseWheelMsg:
		if msg.Button == tea.MouseWheelUp {
			pick(p.cursor - 1)
		} else {
			pick(p.cursor + 1)
		}
	case tea.MouseClickMsg:
		for i, n := range p.names {
			if hit(msg, "theme:"+n) {
				pick(i)
				return commit()
			}
		}
		if !hit(msg, "theme:box") { // click outside closes
			m.setTheme(p.original)
			m.picker = nil
		}
	}
	return nil
}

func (m *Model) pickerView() string {
	t := m.theme
	var rows []string
	rows = append(rows, t.Section.Render("Theme"), "")
	for i, n := range m.picker.names {
		def := Themes[n]
		sw := NewTheme(n, m.isDark).Swatch()
		name := lipgloss.NewStyle().Width(13).Render(n)
		desc := t.Faded.Render(truncate(def.Description, 34))
		line := "  " + sw + "  " + t.Text.Render(name) + desc
		if i == m.picker.cursor {
			line = lipgloss.NewStyle().Foreground(t.Accent).Bold(true).Render("▸ ") + sw + "  " +
				lipgloss.NewStyle().Foreground(t.Accent).Bold(true).Render(name) + t.Dim.Render(truncate(def.Description, 34))
		}
		rows = append(rows, mark("theme:"+n, line))
	}
	rows = append(rows, "", t.Faded.Render("↑↓ preview · enter save · esc cancel · click to pick"))
	box := t.BoxFocused.Padding(1, 2).Render(strings.Join(rows, "\n"))
	return mark("theme:box", box)
}
