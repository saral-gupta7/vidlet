package tui

import (
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/saral-gupta7/vidlet/internal/core"
	"github.com/saral-gupta7/vidlet/internal/timecode"
)

type field int

const (
	fieldFrom field = iota
	fieldTo
	fieldChapter
	fieldFormat
	fieldQuality
	fieldCuts
	fieldGo
)

type downloadKeys struct {
	Move, Change, Start, Cancel, Open, Reveal key.Binding
}

type downloadTab struct {
	sh    *shared
	video *core.Video
	jobs  *jobList

	from, to  textinput.Model
	focus     field
	chapter   int // 0 = custom, else chapters[i-1]
	kind      int
	qualities []int
	quality   int // index into qualities (0 = best)
	precise   bool
	keys      downloadKeys
	width     int
}

func newDownloadTab(sh *shared, v *core.Video, jobs *jobList) *downloadTab {
	mk := func(val string) textinput.Model {
		ti := textinput.New()
		ti.Prompt = ""
		ti.CharLimit = 12
		ti.SetWidth(10)
		ti.SetValue(val)
		return ti
	}
	t := &downloadTab{
		sh: sh, video: v, jobs: jobs,
		from: mk("0:00"), to: mk(timecode.Format(v.Duration)),
		focus: fieldFrom,
		keys: downloadKeys{
			Move:   bind("↑↓", "field", "up", "down"),
			Change: bind("←→", "change", "left", "right"),
			Start:  bind("enter", "download", "enter"),
			Cancel: bind("x", "cancel", "x"),
			Open:   bind("o", "open file", "o"),
			Reveal: bind("r", "reveal", "r"),
		},
	}
	// Quality choices: Best, then the available heights. Default to the
	// largest ≤1080p, which keeps files H.264 and widely playable.
	t.qualities = []int{0}
	for _, h := range v.Heights {
		if h >= 144 {
			t.qualities = append(t.qualities, h)
		}
	}
	for i, h := range t.qualities {
		if h > 0 && h <= 1080 {
			t.quality = i
			break
		}
	}
	t.ApplyTheme()
	return t
}

func (t *downloadTab) Title() string           { return "Download" }
func (t *downloadTab) Resize(w, _ int) tea.Cmd { t.width = w; return nil }
func (t *downloadTab) kindV() core.MediaKind   { return core.MediaKinds[t.kind] }

func (t *downloadTab) ApplyTheme() {
	th := t.sh.theme
	s := textinput.DefaultStyles(th.IsDark)
	s.Focused.Text = th.Title
	s.Blurred.Text = th.Text
	s.Cursor.Color = th.Accent
	t.from.SetStyles(s)
	t.to.SetStyles(s)
}

func (t *downloadTab) Activate() tea.Cmd { return t.syncFocus() }

func (t *downloadTab) Help() []key.Binding {
	k := []key.Binding{t.keys.Move, t.keys.Change, t.keys.Start}
	if t.jobs.running() > 0 {
		k = append(k, t.keys.Cancel)
	}
	if t.jobs.latestDone() != nil {
		k = append(k, t.keys.Open, t.keys.Reveal)
	}
	return k
}

// CapturesKey: while a time field is focused it owns the characters that can
// appear in a timestamp; everything else stays a shortcut.
func (t *downloadTab) CapturesKey(k tea.KeyPressMsg) bool {
	if t.focus != fieldFrom && t.focus != fieldTo {
		return false
	}
	s := k.String()
	if len(k.Text) == 1 && strings.ContainsAny(k.Text, "0123456789:.hms") {
		return true
	}
	switch s {
	case "backspace", "delete", "ctrl+a", "ctrl+e", "ctrl+w", "ctrl+k", "ctrl+u", "home", "end":
		return true
	}
	return false
}

func (t *downloadTab) Update(msg tea.Msg) (tab, tea.Cmd) {
	if c, ok := isClick(msg); ok {
		return t, t.updateMouse(c)
	}
	k, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return t, nil
	}
	switch {
	case k.String() == "up" || k.String() == "shift+up":
		return t, t.moveFocus(-1)
	case k.String() == "down":
		return t, t.moveFocus(1)
	case key.Matches(k, t.keys.Start):
		return t, t.start()
	case key.Matches(k, t.keys.Cancel):
		if t.jobs.cancelLatest() {
			return t, toast(toastInfo, "Canceling…")
		}
		return t, nil
	case key.Matches(k, t.keys.Open):
		if j := t.jobs.latestDone(); j != nil {
			if err := core.Open(j.path); err != nil {
				return t, toastErr(err)
			}
		}
		return t, nil
	case key.Matches(k, t.keys.Reveal):
		if j := t.jobs.latestDone(); j != nil {
			if err := core.Reveal(j.path); err != nil {
				return t, toastErr(err)
			}
		}
		return t, nil
	}

	switch t.focus {
	case fieldFrom, fieldTo:
		if k.String() == "left" || k.String() == "right" {
			break
		}
		var cmd tea.Cmd
		if t.focus == fieldFrom {
			t.from, cmd = t.from.Update(msg)
		} else {
			t.to, cmd = t.to.Update(msg)
		}
		t.chapter = 0 // manual edit → custom range
		return t, cmd
	}

	d := 0
	switch k.String() {
	case "left", "h":
		d = -1
	case "right", "l", "space":
		d = 1
	}
	if d == 0 {
		return t, nil
	}
	t.change(t.focus, d)
	return t, nil
}

func (t *downloadTab) start() tea.Cmd {
	req, err := t.request()
	if err != nil {
		return toastErr(err)
	}
	return t.jobs.start(req, t.describe(req))
}
