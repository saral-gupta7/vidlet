package tui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/saral-gupta7/vidlet/internal/core"
	"github.com/saral-gupta7/vidlet/internal/timecode"
)

// tab is one feature panel on the video screen.
type tab interface {
	Title() string
	// Activate is called every time the tab becomes visible.
	Activate() tea.Cmd
	Update(tea.Msg) (tab, tea.Cmd)
	View(width, height int) string
	// Resize is called with the body size; it may return a command (e.g. to
	// upload an image at the new size).
	Resize(width, height int) tea.Cmd
	ApplyTheme()
	Help() []key.Binding
	// CapturesKey reports whether the tab wants k for itself (e.g. typing in
	// a text field) so global shortcuts must not handle it.
	CapturesKey(k tea.KeyPressMsg) bool
}

type videoModel struct {
	sh     *shared
	video  *core.Video
	tabs   []tab
	active int
	width  int
	height int
}

func newVideoModel(sh *shared, v *core.Video) *videoModel {
	m := &videoModel{sh: sh, video: v}
	m.tabs = []tab{newInfoTab(sh, v), newThumbTab(sh, v), newTranscriptTab(sh, v), newDownloadTab(sh, v, sh.jobs)}
	return m
}

func (m *videoModel) Init() tea.Cmd { return m.tabs[m.active].Activate() }

func (m *videoModel) applyTheme() {
	for _, t := range m.tabs {
		t.ApplyTheme()
	}
}

func (m *videoModel) capturesKey(k tea.KeyPressMsg) bool { return m.tabs[m.active].CapturesKey(k) }

// chromeHeight is everything above the tab body: blank, header, blank,
// tab bar (2 lines) and a spacer.
func (m *videoModel) chromeHeight() int { return lipgloss.Height(m.header(m.width)) + 5 }

func (m *videoModel) resize(w, h int) tea.Cmd {
	m.width, m.height = w, h
	bodyW, bodyH := m.bodySize()
	var cmds []tea.Cmd
	for _, t := range m.tabs {
		cmds = append(cmds, t.Resize(bodyW, bodyH))
	}
	return tea.Batch(cmds...)
}

func (m *videoModel) bodySize() (int, int) {
	return max(10, m.width-4), max(3, m.height-1-m.chromeHeight())
}

func (m *videoModel) setTab(i int) tea.Cmd {
	i = (i + len(m.tabs)) % len(m.tabs)
	if i == m.active {
		return nil
	}
	m.active = i
	return m.tabs[i].Activate()
}

func (m *videoModel) Update(msg tea.Msg) (*videoModel, tea.Cmd) {
	if k, ok := msg.(tea.KeyPressMsg); ok {
		switch {
		case key.Matches(k, keys.NextTab):
			return m, m.setTab(m.active + 1)
		case key.Matches(k, keys.PrevTab):
			return m, m.setTab(m.active - 1)
		}
		if !m.capturesKey(k) {
			switch {
			case key.Matches(k, keys.Tab1):
				return m, m.setTab(0)
			case key.Matches(k, keys.Tab2):
				return m, m.setTab(1)
			case key.Matches(k, keys.Tab3):
				return m, m.setTab(2)
			case key.Matches(k, keys.Tab4):
				return m, m.setTab(3)
			}
		}
		var cmd tea.Cmd
		m.tabs[m.active], cmd = m.tabs[m.active].Update(msg)
		return m, cmd
	}
	if c, ok := isClick(msg); ok {
		for i := range m.tabs {
			if hit(c, fmt.Sprintf("tab:%d", i)) {
				return m, m.setTab(i)
			}
		}
		if hit(c, "header:url") {
			return m, copyText("link", "link", m.video.URL)
		}
	}
	if isInput(msg) {
		var cmd tea.Cmd
		m.tabs[m.active], cmd = m.tabs[m.active].Update(msg)
		return m, cmd
	}
	// Non-input messages fan out: each tab ignores what it doesn't own.
	var cmds []tea.Cmd
	for i := range m.tabs {
		var cmd tea.Cmd
		m.tabs[i], cmd = m.tabs[i].Update(msg)
		cmds = append(cmds, cmd)
	}
	return m, tea.Batch(cmds...)
}

func (m *videoModel) header(width int) string {
	t := m.sh.theme
	v := m.video
	innerW := max(10, width-4)

	title := t.Title.Render(truncate(v.Title, innerW))

	var meta []string
	ch := v.Channel
	if v.Verified {
		ch += " ✓"
	}
	if ch != "" {
		meta = append(meta, ch)
	}
	if v.Duration > 0 {
		meta = append(meta, timecode.Format(v.Duration))
	}
	if v.Views != nil {
		meta = append(meta, core.HumanCount(*v.Views)+" views")
	}
	if !v.Uploaded.IsZero() {
		meta = append(meta, v.Uploaded.Format("2 Jan 2006"))
	}
	if len(v.Heights) > 0 {
		meta = append(meta, fmt.Sprintf("%dp", v.Heights[0]))
	}
	if v.IsLive() {
		meta = append(meta, t.Err.Render("● live"))
	}
	sub := t.Dim.Render(truncate(strings.Join(meta, "  ·  "), innerW))

	brand := t.Badge.Render("vidlet")
	crumbs := brand + "  " + mark("header:url", t.Faded.Render(v.ID+" · copy"))

	return lipgloss.JoinVertical(lipgloss.Left, crumbs, "", title, sub)
}

func (m *videoModel) tabBar(width int) string {
	t := m.sh.theme
	var parts []string
	for i, tb := range m.tabs {
		label := fmt.Sprintf("%d %s", i+1, tb.Title())
		if i == m.active {
			parts = append(parts, mark(fmt.Sprintf("tab:%d", i), t.TabActive.Render(label)))
		} else {
			parts = append(parts, mark(fmt.Sprintf("tab:%d", i), t.TabInactive.Render(label)))
		}
	}
	bar := lipgloss.JoinHorizontal(lipgloss.Top, parts...)

	// Underline: accent under the active tab, faint elsewhere.
	var under strings.Builder
	for i, p := range parts {
		w := lipgloss.Width(p)
		if i == m.active {
			under.WriteString(lipgloss.NewStyle().Foreground(t.Accent).Render(strings.Repeat("━", w)))
		} else {
			under.WriteString(lipgloss.NewStyle().Foreground(t.Border).Render(strings.Repeat("─", w)))
		}
	}
	rest := width - lipgloss.Width(bar)
	if rest > 0 {
		under.WriteString(lipgloss.NewStyle().Foreground(t.Border).Render(strings.Repeat("─", rest)))
	}
	return bar + "\n" + under.String()
}

func (m *videoModel) View(width, height int) string {
	pad := lipgloss.NewStyle().Padding(0, 2)
	header := pad.Render(m.header(width))
	tabs := pad.Render(m.tabBar(width - 4))
	bodyW, bodyH := m.bodySize()
	body := m.tabs[m.active].View(bodyW, bodyH)
	body = pad.Render(lipgloss.NewStyle().Width(bodyW).Height(bodyH).MaxHeight(bodyH).Render(body))
	return lipgloss.JoinVertical(lipgloss.Left, "", header, "", tabs, "", body)
}

func (m *videoModel) helpLine() string {
	t := m.sh.theme
	var parts []string
	for _, b := range m.tabs[m.active].Help() {
		if !b.Enabled() {
			continue
		}
		h := b.Help()
		parts = append(parts, t.Key.Render(h.Key)+" "+t.KeyDesc.Render(h.Desc))
	}
	if _, searching := m.tabs[m.active].(*transcriptTab); !searching || !m.tabs[m.active].(*transcriptTab).searching {
		parts = append(parts, t.Key.Render("1-4")+" "+t.KeyDesc.Render("tabs"),
			t.Key.Render("esc")+" "+t.KeyDesc.Render("new"), t.Key.Render("q")+" "+t.KeyDesc.Render("quit"))
	}
	return strings.Join(parts, t.Faded.Render("  ·  "))
}
