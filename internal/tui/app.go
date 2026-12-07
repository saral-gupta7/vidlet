package tui

import (
	"context"
	"errors"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/saral-gupta7/vidlet/internal/core"
)

type screen int

const (
	screenHome screen = iota
	screenVideo
)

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
