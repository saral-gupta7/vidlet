package tui

import (
	"errors"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/saral-gupta7/vidlet/internal/ytdlp"
)

func (m *Model) View() tea.View {
	var v tea.View
	v.AltScreen = true
	v.WindowTitle = "vidlet"
	v.MouseMode = tea.MouseModeCellMotion
	if m.quitting || m.width == 0 {
		return v
	}

	bodyH := m.height - 1
	var body string
	switch m.screen {
	case screenVideo:
		body = m.video.View(m.width, bodyH)
		v.WindowTitle = "vidlet · " + m.video.video.Title
	default:
		body = m.home.View(m.width, bodyH)
	}
	if m.picker != nil {
		body = lipgloss.Place(m.width, bodyH, lipgloss.Center, lipgloss.Center, m.pickerView())
	}
	body = lipgloss.NewStyle().Width(m.width).Height(bodyH).MaxHeight(bodyH).Render(body)
	v.SetContent(scanZones(body + "\n" + m.footer()))

	if p, ok := m.sh.jobs.nativeProgress(); ok {
		v.ProgressBar = p
	}
	return v
}

func (m *Model) footer() string {
	t := m.theme
	themeBtn := mark("footer:theme", t.Faded.Render("◐ ")+t.Dim.Render(m.theme.Name))
	right := themeBtn + t.Faded.Render("  "+truncate("→ "+prettyPath(m.sh.opts.OutDir), max(12, m.width/4))+" ")

	var left string
	switch {
	case m.toast != nil:
		st := t.Dim
		icon := "•"
		switch m.toast.kind {
		case toastSuccess:
			st, icon = t.OK, "✓"
		case toastError:
			st, icon = t.Err, "✗"
		}
		left = " " + st.Render(icon+" "+m.toast.text)
	case m.screen == screenVideo:
		left = " " + m.video.helpLine()
	default:
		left = " " + t.Key.Render("ctrl+t") + " " + t.KeyDesc.Render("theme")
	}

	room := m.width - lipgloss.Width(right) - 1
	if lipgloss.Width(left) > room {
		left = truncate(left, room)
	}
	gap := max(0, m.width-lipgloss.Width(left)-lipgloss.Width(right))
	return left + strings.Repeat(" ", gap) + right
}

func hintFor(err error) string {
	var ye *ytdlp.Error
	if errors.As(err, &ye) {
		return ye.Hint()
	}
	return ""
}
