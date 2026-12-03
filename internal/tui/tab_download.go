package tui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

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
	kind      int // index into core.MediaKinds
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

func (t *downloadTab) fields() []field {
	f := []field{fieldFrom, fieldTo}
	if len(t.video.Chapters) > 0 {
		f = append(f, fieldChapter)
	}
	f = append(f, fieldFormat)
	if !t.kindV().IsAudio() && len(t.qualities) > 1 {
		f = append(f, fieldQuality)
	}
	if req, err := t.request(); err == nil && req.IsClip() {
		f = append(f, fieldCuts)
	}
	return append(f, fieldGo)
}

func (t *downloadTab) syncFocus() tea.Cmd {
	t.from.Blur()
	t.to.Blur()
	switch t.focus {
	case fieldFrom:
		t.from.CursorEnd()
		return t.from.Focus()
	case fieldTo:
		t.to.CursorEnd()
		return t.to.Focus()
	}
	return nil
}

func (t *downloadTab) moveFocus(d int) tea.Cmd {
	fs := t.fields()
	idx := 0
	for i, f := range fs {
		if f == t.focus {
			idx = i
		}
	}
	t.focus = fs[clamp(idx+d, 0, len(fs)-1)]
	return t.syncFocus()
}

func (t *downloadTab) focusField(f field) tea.Cmd {
	t.focus = f
	return t.syncFocus()
}

func (t *downloadTab) updateMouse(msg tea.MouseClickMsg) tea.Cmd {
	if hit(msg, "dl:go") {
		t.focus = fieldGo
		t.syncFocus()
		return t.start()
	}
	for _, f := range t.fields() {
		id := fmt.Sprint(int(f))
		switch {
		case hit(msg, "dl:prev:"+id):
			cmd := t.focusField(f)
			t.change(f, -1)
			return cmd
		case hit(msg, "dl:next:"+id):
			cmd := t.focusField(f)
			t.change(f, 1)
			return cmd
		case hit(msg, "dl:row:"+id):
			return t.focusField(f)
		}
	}
	for _, j := range t.jobs.jobs {
		id := fmt.Sprint(j.id)
		switch {
		case hit(msg, "job:open:"+id):
			if err := core.Open(j.path); err != nil {
				return toastErr(err)
			}
			return nil
		case hit(msg, "job:reveal:"+id):
			if err := core.Reveal(j.path); err != nil {
				return toastErr(err)
			}
			return nil
		case hit(msg, "job:copy:"+id):
			return copyText("job", "file path", j.path)
		case hit(msg, "job:cancel:"+id):
			j.cancel()
			return toast(toastInfo, "Canceling…")
		}
	}
	return nil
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

// change steps a selector field by d.
func (t *downloadTab) change(f field, d int) {
	switch f {
	case fieldChapter:
		n := len(t.video.Chapters) + 1
		t.chapter = (t.chapter + d + n) % n
		if t.chapter == 0 {
			t.from.SetValue("0:00")
			t.to.SetValue(timecode.Format(t.video.Duration))
		} else {
			c := t.video.Chapters[t.chapter-1]
			t.from.SetValue(timecode.FormatPrecise(c.Start))
			t.to.SetValue(timecode.FormatPrecise(c.End))
		}
	case fieldFormat:
		t.kind = (t.kind + d + len(core.MediaKinds)) % len(core.MediaKinds)
	case fieldQuality:
		t.quality = (t.quality + d + len(t.qualities)) % len(t.qualities)
	case fieldCuts:
		t.precise = !t.precise
	}
}

func (t *downloadTab) request() (core.DownloadRequest, error) {
	start, err := timecode.Parse(t.from.Value())
	if err != nil {
		return core.DownloadRequest{}, fmt.Errorf("from: %w", err)
	}
	end, err := timecode.Parse(t.to.Value())
	if err != nil {
		return core.DownloadRequest{}, fmt.Errorf("to: %w", err)
	}
	if t.video.Duration > 0 && end >= t.video.Duration {
		end = 0 // to the end
	}
	req := core.DownloadRequest{
		Video: t.video, Kind: t.kindV(), MaxHeight: t.qualities[t.quality],
		Start: start, End: end, Precise: t.precise, OutDir: t.sh.opts.OutDir,
	}
	return req, req.Validate()
}

func (t *downloadTab) describe(req core.DownloadRequest) string {
	var parts []string
	if req.IsClip() {
		end := req.End
		if end == 0 {
			end = t.video.Duration
		}
		parts = append(parts, fmt.Sprintf("clip %s–%s", timecode.Format(req.Start), timecode.Format(end)))
	} else {
		parts = append(parts, "full")
	}
	parts = append(parts, string(req.Kind))
	if !req.Kind.IsAudio() {
		if req.MaxHeight > 0 {
			parts = append(parts, fmt.Sprintf("%dp", req.MaxHeight))
		} else {
			parts = append(parts, "best")
		}
	}
	if req.IsClip() && req.Precise {
		parts = append(parts, "precise")
	}
	return strings.Join(parts, " · ")
}

func (t *downloadTab) start() tea.Cmd {
	req, err := t.request()
	if err != nil {
		return toastErr(err)
	}
	return t.jobs.start(req, t.describe(req))
}

func (t *downloadTab) View(w, h int) string {
	th := t.sh.theme
	fs := t.fields()
	has := func(f field) bool {
		for _, x := range fs {
			if x == f {
				return true
			}
		}
		return false
	}

	row := func(f field, label, control string) string {
		marker := "  "
		lbl := th.Label.Render(label)
		if t.focus == f {
			marker = lipgloss.NewStyle().Foreground(th.Accent).Bold(true).Render("▸ ")
			lbl = lipgloss.NewStyle().Foreground(th.Accent).Width(12).Render(label)
		}
		return mark("dl:row:"+fmt.Sprint(int(f)), marker+lbl) + control
	}
	selector := func(f field, val string) string {
		id := fmt.Sprint(int(f))
		arrow := th.Faded
		text := th.Text
		if t.focus == f {
			arrow = lipgloss.NewStyle().Foreground(th.Accent)
			text = th.Title
		}
		return mark("dl:prev:"+id, arrow.Render("◂ ")) + mark("dl:row:"+id, text.Render(val)) + mark("dl:next:"+id, arrow.Render(" ▸"))
	}
	input := func(f field, ti textinput.Model) string {
		box := lipgloss.NewStyle().Width(11).Render(ti.View())
		if t.focus == f {
			br := lipgloss.NewStyle().Foreground(th.Accent)
			return mark("dl:row:"+fmt.Sprint(int(f)), br.Render("[")+box+br.Render("]"))
		}
		return mark("dl:row:"+fmt.Sprint(int(f)), th.Faded.Render("[")+box+th.Faded.Render("]"))
	}

	var lines []string
	lines = append(lines, th.Section.Render("New download"), "")
	lines = append(lines,
		row(fieldFrom, "From", input(fieldFrom, t.from)+th.Faded.Render("  e.g. 1:20, 90, 1m30s")),
		row(fieldTo, "To", input(fieldTo, t.to)+th.Faded.Render("  of "+timecode.Format(t.video.Duration))))
	if has(fieldChapter) {
		name := "Custom range"
		if t.chapter > 0 {
			c := t.video.Chapters[t.chapter-1]
			name = fmt.Sprintf("%s  (%s–%s)", c.Title, timecode.Format(c.Start), timecode.Format(c.End))
		}
		lines = append(lines, row(fieldChapter, "Chapter", selector(fieldChapter, truncate(name, w-24))))
	}
	lines = append(lines, row(fieldFormat, "Format", selector(fieldFormat, t.kindV().Label())))
	if has(fieldQuality) {
		q := "Best available"
		if h := t.qualities[t.quality]; h > 0 {
			q = fmt.Sprintf("%dp", h)
			if h <= 1080 {
				q += th.Faded.Render("  H.264")
			}
		}
		lines = append(lines, row(fieldQuality, "Quality", selector(fieldQuality, q)))
	}
	if has(fieldCuts) {
		c := "Fast  " + th.Faded.Render("snaps to keyframes")
		if t.precise {
			c = "Precise  " + th.Faded.Render("frame-accurate, re-encodes edges")
		}
		lines = append(lines, row(fieldCuts, "Cuts", selector(fieldCuts, c)))
	}

	// Summary + button.
	req, err := t.request()
	summary := ""
	if err != nil {
		summary = th.Err.Render("✗ " + errText(err))
	} else {
		dur := t.video.Duration
		if req.IsClip() {
			end := req.End
			if end == 0 {
				end = dur
			}
			dur = end - req.Start
		}
		summary = th.Dim.Render(fmt.Sprintf("%s  ·  %s long", t.describe(req), timecode.Format(dur)))
	}
	btn := lipgloss.NewStyle().Padding(0, 2).Foreground(th.Muted).Border(lipgloss.RoundedBorder()).BorderForeground(th.Border)
	if t.focus == fieldGo {
		btn = btn.Foreground(lipgloss.Color("#FFFFFF")).Background(th.Accent).BorderForeground(th.Accent).Bold(true)
	}
	button := mark("dl:go", btn.Render("↓ Download"))
	lines = append(lines, "", lipgloss.NewStyle().PaddingLeft(2).Render(lipgloss.JoinHorizontal(lipgloss.Center, button, "   ", summary)))

	form := strings.Join(lines, "\n")
	used := lipgloss.Height(form) + 3
	jobsTitle := th.Section.Render("Downloads")
	if n := t.jobs.running(); n > 0 {
		jobsTitle += th.Faded.Render(fmt.Sprintf("  %d running", n))
	}
	maxJobs := max(1, (h-used-2)/2)
	return form + "\n\n" + jobsTitle + "\n" + t.jobs.View(w, maxJobs)
}
