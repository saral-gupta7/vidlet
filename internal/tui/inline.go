package tui

import (
	"context"
	"errors"
	"os"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/saral-gupta7/vidlet/internal/core"
)

// RunDownload performs a download with an inline progress display on stderr
// (no alt screen), for the non-interactive `clip` command. When stderr isn't
// a terminal it downloads silently.
func RunDownload(ctx context.Context, svc *core.Service, req core.DownloadRequest, theme string) (string, error) {
	if st, err := os.Stderr.Stat(); err != nil || st.Mode()&os.ModeCharDevice == 0 {
		return svc.Download(ctx, req, nil)
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	th := NewTheme(theme, true)
	sh := &shared{ctx: ctx, svc: svc, opts: Options{OutDir: req.OutDir, Theme: theme}, theme: &th, images: &imageCache{}}
	sh.jobs = &jobList{sh: sh}
	m := &inlineModel{sh: sh, req: req}

	p := tea.NewProgram(m, tea.WithContext(ctx), tea.WithOutput(os.Stderr))
	if _, err := p.Run(); err != nil && !errors.Is(err, tea.ErrProgramKilled) {
		return "", err
	}
	if m.err == nil && m.path == "" {
		return "", context.Canceled
	}
	return m.path, m.err
}

type inlineModel struct {
	sh    *shared
	req   core.DownloadRequest
	width int
	path  string
	err   error
	done  bool
}

func (m *inlineModel) Init() tea.Cmd {
	detail := string(m.req.Kind)
	if m.req.IsClip() {
		detail = "clip · " + detail
	}
	return tea.Batch(tea.RequestBackgroundColor, m.sh.jobs.start(m.req, detail))
}

func (m *inlineModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
	case tea.BackgroundColorMsg:
		*m.sh.theme = NewTheme(m.sh.opts.Theme, msg.IsDark())
	case tea.KeyPressMsg:
		if s := msg.String(); s == "ctrl+c" || s == "q" || s == "esc" {
			m.sh.jobs.cancelLatest()
		}
	case jobDoneMsg:
		m.sh.jobs.Update(msg) // records status; toast cmd is irrelevant inline
		m.path, m.err, m.done = msg.path, msg.err, true
		return m, tea.Quit
	case jobEventMsg, animTickMsg:
		return m, m.sh.jobs.Update(msg)
	}
	return m, nil
}

func (m *inlineModel) View() tea.View {
	if m.done {
		return tea.NewView("")
	}
	w := m.width
	if w == 0 {
		w = 80
	}
	body := m.sh.jobs.View(min(w, 100), 1)
	hint := m.sh.theme.Faded.Render("  ctrl+c to cancel")
	v := tea.NewView(lipgloss.JoinVertical(lipgloss.Left, body, hint))
	if p, ok := m.sh.jobs.nativeProgress(); ok {
		v.ProgressBar = p
	}
	return v
}
