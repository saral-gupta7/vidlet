// Package tui is vidlet's interactive terminal UI, built on Bubble Tea.
package tui

import (
	"context"
	"errors"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/saral-gupta7/vidlet/internal/config"
	"github.com/saral-gupta7/vidlet/internal/core"
	"github.com/saral-gupta7/vidlet/internal/ytdlp"
)

type screen int

const (
	screenHome screen = iota
	screenVideo
)

// Model is the root Bubble Tea model.
type Model struct {
	sh     *shared
	theme  Theme
	isDark bool
	width  int
	height int

	screen screen
	home   homeModel
	video  *videoModel
	picker *themePicker // non-nil while the theme picker is open

	toast      *toastMsg
	toastID    int
	quitArmed  bool
	quitting   bool
	cancelRoot context.CancelFunc
}

// Run starts the interactive UI and blocks until it exits.
func Run(ctx context.Context, svc *core.Service, opts Options) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	enableZones()
	m := newModel(ctx, cancel, svc, opts)
	_, err := tea.NewProgram(m, tea.WithContext(ctx)).Run()
	if errors.Is(err, tea.ErrProgramKilled) && ctx.Err() != nil {
		return nil
	}
	return err
}

func newModel(ctx context.Context, cancel context.CancelFunc, svc *core.Service, opts Options) *Model {
	if opts.Theme == "" {
		opts.Theme = DefaultTheme
	}
	if opts.Images == "" {
		opts.Images = ImagesBlocks
	}
	m := &Model{theme: NewTheme(opts.Theme, true), isDark: true, cancelRoot: cancel}
	m.sh = &shared{ctx: ctx, svc: svc, opts: opts, theme: &m.theme, images: &imageCache{}}
	m.sh.jobs = &jobList{sh: m.sh}
	m.home = newHome(m.sh)
	return m
}

func (m *Model) Init() tea.Cmd {
	cmds := []tea.Cmd{tea.RequestBackgroundColor, m.home.Init()}
	if m.sh.opts.Initial != "" {
		var cmd tea.Cmd
		m.home.input.SetValue(m.sh.opts.Initial)
		m.home, cmd = m.home.resolve(m.sh.opts.Initial)
		cmds = append(cmds, cmd)
	}
	return tea.Batch(cmds...)
}

// setTheme switches the active theme and restyles every component.
func (m *Model) setTheme(name string) {
	m.theme = NewTheme(name, m.isDark)
	m.sh.opts.Theme = m.theme.Name
	m.home.applyTheme()
	if m.video != nil {
		m.video.applyTheme()
	}
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		if m.video != nil {
			return m, m.video.resize(m.width, m.height)
		}
		return m, nil

	case tea.BackgroundColorMsg:
		m.isDark = msg.IsDark()
		m.setTheme(m.sh.opts.Theme)
		return m, nil

	case toastMsg:
		m.toastID++
		m.toast = &msg
		d := 3 * time.Second
		if msg.kind == toastError {
			d = 8 * time.Second
		}
		return m, after(d, clearToastMsg{id: m.toastID})

	case clearToastMsg:
		if msg.id == m.toastID {
			m.toast = nil
		}
		return m, nil

	case copiedMsg:
		// Let the owning tab flash its "copied" state, then confirm.
		var cmd tea.Cmd
		if m.video != nil {
			m.video, cmd = m.video.Update(msg)
		}
		return m, tea.Batch(cmd, toast(toastSuccess, "Copied "+msg.what))

	case jobEventMsg, jobDoneMsg, animTickMsg:
		return m, m.sh.jobs.Update(msg)

	case resolvedMsg:
		var cmd tea.Cmd
		m.home, cmd = m.home.Update(msg)
		if msg.err != nil {
			return m, cmd
		}
		m.home.remember(msg.video)
		m.video = newVideoModel(m.sh, msg.video)
		rcmd := m.video.resize(m.width, m.height)
		m.screen = screenVideo
		m.quitArmed = false
		return m, tea.Batch(cmd, rcmd, m.video.Init())

	case tea.KeyPressMsg:
		if m.picker != nil {
			return m, m.updatePicker(msg)
		}
		if cmd, handled := m.handleGlobalKey(msg); handled {
			return m, cmd
		}

	case tea.MouseClickMsg:
		if m.picker != nil {
			return m, m.updatePicker(msg)
		}
		if _, ok := isClick(msg); ok && hit(msg, "footer:theme") {
			m.openPicker()
			return m, nil
		}
	}

	if m.picker != nil && isInput(msg) {
		if _, ok := msg.(tea.MouseWheelMsg); ok {
			return m, m.updatePicker(msg)
		}
		return m, nil
	}

	// Background messages (downloads, fetches) must reach the video screen
	// even while the home screen is showing.
	var cmds []tea.Cmd
	if m.video != nil && (m.screen == screenVideo || !isInput(msg)) {
		var cmd tea.Cmd
		m.video, cmd = m.video.Update(msg)
		cmds = append(cmds, cmd)
	}
	if m.screen == screenHome {
		var cmd tea.Cmd
		m.home, cmd = m.home.Update(msg)
		cmds = append(cmds, cmd)
	}
	return m, tea.Batch(cmds...)
}

func isInput(msg tea.Msg) bool {
	switch msg.(type) {
	case tea.KeyPressMsg, tea.KeyReleaseMsg, tea.PasteMsg, tea.MouseMsg:
		return true
	}
	return false
}

func (m *Model) handleGlobalKey(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	k := msg.String()
	if k == "ctrl+c" {
		return m.quit(), true
	}
	if k != "q" {
		m.quitArmed = false
	}
	if k == "ctrl+t" {
		m.openPicker()
		return nil, true
	}

	switch m.screen {
	case screenHome:
		if k == "esc" {
			if m.home.loading {
				return nil, true
			}
			if m.video != nil {
				m.screen = screenVideo
				return nil, true
			}
			return m.quit(), true
		}
	case screenVideo:
		if m.video.capturesKey(msg) {
			return nil, false
		}
		switch k {
		case "q":
			return m.quit(), true
		case "T":
			m.openPicker()
			return nil, true
		case "esc":
			m.screen = screenHome
			m.home.escAction = "back"
			return m.home.reset(), true
		}
	}
	return nil, false
}

func (m *Model) quit() tea.Cmd {
	if m.sh.jobs.running() > 0 && !m.quitArmed {
		m.quitArmed = true
		return toast(toastError, "Downloads are still running — press q again to cancel them and quit")
	}
	m.quitting = true
	m.cancelRoot()
	// Free any images uploaded to the terminal before leaving.
	if raw := m.sh.images.cleanup(); raw != "" {
		return tea.Sequence(tea.Raw(raw), tea.Quit)
	}
	return tea.Quit
}

// ---- theme picker -----------------------------------------------------------------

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

// ---- view -----------------------------------------------------------------------------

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

// hintFor returns an actionable suggestion for an error, if any.
func hintFor(err error) string {
	var ye *ytdlp.Error
	if errors.As(err, &ye) {
		return ye.Hint()
	}
	return ""
}
