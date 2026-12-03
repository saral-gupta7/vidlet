package tui

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/saral-gupta7/vidlet/internal/core"
	"github.com/saral-gupta7/vidlet/internal/timecode"
	"github.com/saral-gupta7/vidlet/internal/transcript"
)

type transcriptLoadedMsg struct {
	videoID  string
	trackKey string
	tr       *transcript.Transcript
	err      error
	took     time.Duration
}

type transcriptKeys struct {
	Scroll, Track, Timestamps, Format, Save, Copy, Search, Next, Prev, Clear key.Binding
}

type transcriptTab struct {
	sh       *shared
	video    *core.Video
	track    int // index into video.Captions, -1 = none
	loaded   map[string]*transcriptLoadedMsg
	inflight map[string]bool

	vp         viewport.Model
	spin       spinner.Model
	search     textinput.Model
	searching  bool
	query      string
	matches    int
	timestamps bool
	format     int // index into transcript.Formats
	keys       transcriptKeys
	width      int
	height     int
}

func newTranscriptTab(sh *shared, v *core.Video) *transcriptTab {
	vp := viewport.New()
	vp.KeyMap = scrollKeys()
	vp.MouseWheelEnabled = true

	si := textinput.New()
	si.Prompt = "/ "
	si.Placeholder = "search transcript"

	t := &transcriptTab{
		sh: sh, video: v, track: v.DefaultCaption(),
		loaded: map[string]*transcriptLoadedMsg{}, inflight: map[string]bool{},
		vp: vp, search: si, timestamps: true,
		spin: spinner.New(spinner.WithSpinner(spinner.MiniDot)),
		keys: transcriptKeys{
			Scroll:     bind("↑↓", "scroll", "up", "down"),
			Track:      bind("←→", "language", "left", "right", "h", "l"),
			Timestamps: bind("t", "timestamps", "t"),
			Format:     bind("f", "format", "f"),
			Save:       bind("s", "save", "s"),
			Copy:       bind("y", "copy", "y"),
			Search:     bind("/", "search", "/"),
			Next:       bind("n/N", "next/prev", "n"),
			Prev:       bind("", "", "N"),
			Clear:      bind("esc", "clear", "esc"),
		},
	}
	t.ApplyTheme()
	return t
}

func (t *transcriptTab) Title() string { return "Transcript" }
func (t *transcriptTab) CapturesKey(k tea.KeyPressMsg) bool {
	return t.searching || (t.query != "" && k.String() == "esc")
}

func (t *transcriptTab) ApplyTheme() {
	th := t.sh.theme
	t.spin.Style = lipgloss.NewStyle().Foreground(th.Accent)
	t.vp.HighlightStyle = th.Highlight
	t.vp.SelectedHighlightStyle = th.HighlightSelected
	s := textinput.DefaultStyles(th.IsDark)
	s.Focused.Prompt = lipgloss.NewStyle().Foreground(th.Accent).Bold(true)
	s.Focused.Text = th.Text
	s.Focused.Placeholder = th.Faded
	s.Blurred = s.Focused
	s.Blurred.Prompt = th.Dim
	t.search.SetStyles(s)
	t.render()
}

func (t *transcriptTab) Help() []key.Binding {
	if t.searching {
		return []key.Binding{bind("enter", "done", "enter"), bind("esc", "cancel", "esc")}
	}
	if t.query != "" {
		return []key.Binding{t.keys.Next, bind("/", "edit search", "/"), t.keys.Clear, t.keys.Scroll}
	}
	k := []key.Binding{t.keys.Scroll}
	if len(t.video.Captions) > 1 {
		k = append(k, t.keys.Track)
	}
	return append(k, t.keys.Search, t.keys.Timestamps, t.keys.Format, t.keys.Save, t.keys.Copy)
}

func (t *transcriptTab) Resize(w, h int) tea.Cmd {
	t.width, t.height = w, h
	t.vp.SetWidth(w - 2)
	t.vp.SetHeight(max(1, h-5))
	t.search.SetWidth(min(40, w-24))
	t.render()
	return nil
}

func (t *transcriptTab) current() *transcriptLoadedMsg {
	if t.track < 0 {
		return nil
	}
	return t.loaded[t.video.Captions[t.track].Key()]
}

func (t *transcriptTab) Activate() tea.Cmd { return t.load() }

func (t *transcriptTab) load() tea.Cmd {
	if t.track < 0 {
		return nil
	}
	track := t.video.Captions[t.track]
	k := track.Key()
	if t.loaded[k] != nil || t.inflight[k] {
		return nil
	}
	t.inflight[k] = true
	sh, v := t.sh, t.video
	return tea.Batch(t.spin.Tick, func() tea.Msg {
		ctx, cancel := context.WithTimeout(sh.ctx, 90*time.Second)
		defer cancel()
		start := time.Now()
		tr, err := sh.svc.Transcript(ctx, v, track)
		return transcriptLoadedMsg{videoID: v.ID, trackKey: k, tr: tr, err: err, took: time.Since(start)}
	})
}

func (t *transcriptTab) Update(msg tea.Msg) (tab, tea.Cmd) {
	switch msg := msg.(type) {
	case transcriptLoadedMsg:
		if msg.videoID != t.video.ID {
			return t, nil
		}
		delete(t.inflight, msg.trackKey)
		t.loaded[msg.trackKey] = &msg
		t.render()
		t.vp.GotoTop()
		return t, nil

	case spinner.TickMsg:
		if len(t.inflight) == 0 {
			return t, nil
		}
		var cmd tea.Cmd
		t.spin, cmd = t.spin.Update(msg)
		return t, cmd

	case tea.KeyPressMsg:
		if t.searching {
			return t, t.updateSearch(msg)
		}
		switch {
		case key.Matches(msg, t.keys.Search):
			t.searching = true
			return t, t.search.Focus()
		case t.query != "" && key.Matches(msg, t.keys.Clear):
			t.query = ""
			t.search.Reset()
			t.vp.ClearHighlights()
			t.matches = 0
			return t, nil
		case key.Matches(msg, t.keys.Next):
			t.vp.HighlightNext()
			return t, nil
		case key.Matches(msg, t.keys.Prev):
			t.vp.HighlightPrevious()
			return t, nil
		case key.Matches(msg, t.keys.Track) && len(t.video.Captions) > 1:
			d := 1
			if s := msg.String(); s == "left" || s == "h" {
				d = -1
			}
			return t, t.switchTrack(d)
		case key.Matches(msg, t.keys.Timestamps):
			t.toggleTimestamps()
			return t, nil
		case key.Matches(msg, t.keys.Format):
			t.format = (t.format + 1) % len(transcript.Formats)
			return t, nil
		case key.Matches(msg, t.keys.Save):
			return t, t.save()
		case key.Matches(msg, t.keys.Copy):
			return t, t.copyAll()
		}

	case tea.MouseClickMsg:
		switch {
		case hit(msg, "tr:prev"):
			return t, t.switchTrack(-1)
		case hit(msg, "tr:next"):
			return t, t.switchTrack(1)
		case hit(msg, "tr:copy"):
			return t, t.copyAll()
		case hit(msg, "tr:save"):
			return t, t.save()
		case hit(msg, "tr:fmt"):
			t.format = (t.format + 1) % len(transcript.Formats)
			return t, nil
		case hit(msg, "tr:ts"):
			t.toggleTimestamps()
			return t, nil
		case hit(msg, "tr:search"):
			t.searching = true
			return t, t.search.Focus()
		}
		return t, nil
	}
	var cmd tea.Cmd
	t.vp, cmd = t.vp.Update(msg)
	return t, cmd
}

func (t *transcriptTab) switchTrack(d int) tea.Cmd {
	if len(t.video.Captions) < 2 {
		return nil
	}
	t.track = (t.track + d + len(t.video.Captions)) % len(t.video.Captions)
	t.render()
	t.vp.GotoTop()
	return t.load()
}

func (t *transcriptTab) toggleTimestamps() {
	t.timestamps = !t.timestamps
	off := t.vp.ScrollPercent()
	t.render()
	t.vp.SetYOffset(int(off * float64(max(0, t.vp.TotalLineCount()-t.vp.Height()))))
}

func (t *transcriptTab) copyAll() tea.Cmd {
	cur := t.current()
	if cur == nil || cur.tr == nil {
		return nil
	}
	what := fmt.Sprintf("transcript (%s words)", core.Grouped(int64(cur.tr.WordCount())))
	return copyText("transcript", what, cur.tr.Text(t.timestamps))
}

func (t *transcriptTab) updateSearch(msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "esc":
		t.searching = false
		t.search.Blur()
		if t.query == "" {
			t.search.Reset()
		} else {
			t.search.SetValue(t.query)
		}
		return nil
	case "enter":
		t.searching = false
		t.search.Blur()
		t.query = strings.TrimSpace(t.search.Value())
		t.applySearch()
		return nil
	}
	var cmd tea.Cmd
	t.search, cmd = t.search.Update(msg)
	// Live search as you type.
	t.query = strings.TrimSpace(t.search.Value())
	t.applySearch()
	return cmd
}

func (t *transcriptTab) applySearch() {
	t.vp.ClearHighlights()
	t.matches = 0
	if t.query == "" {
		return
	}
	re, err := regexp.Compile("(?i)" + regexp.QuoteMeta(t.query))
	if err != nil {
		return
	}
	m := re.FindAllStringIndex(t.vp.GetContent(), -1)
	t.matches = len(m)
	t.vp.SetHighlights(m)
}

func (t *transcriptTab) save() tea.Cmd {
	cur := t.current()
	if cur == nil || cur.tr == nil {
		return toast(toastInfo, "Nothing to save yet")
	}
	f := transcript.Formats[t.format]
	out, err := cur.tr.Render(f, t.timestamps)
	if err != nil {
		return toastErr(err)
	}
	name := fmt.Sprintf("%s [%s].%s.%s", core.SafeName(t.video.Title), t.video.ID, cur.tr.Lang, f)
	path, err := core.WriteFile(t.sh.opts.OutDir, name, []byte(out))
	if err != nil {
		return toastErr(err)
	}
	return toast(toastSuccess, "Saved "+baseName(path))
}

func (t *transcriptTab) render() {
	if t.width == 0 {
		return
	}
	cur := t.current()
	if cur == nil || cur.tr == nil {
		t.vp.SetContent("")
		return
	}
	th := t.sh.theme
	w := t.vp.Width()
	var b strings.Builder
	if t.timestamps {
		tsW := 9
		tsStyle := lipgloss.NewStyle().Foreground(th.Accent).Width(tsW)
		textStyle := th.Text.Width(max(10, w-tsW))
		for _, s := range cur.tr.Segments {
			b.WriteString(lipgloss.JoinHorizontal(lipgloss.Top, tsStyle.Render(timecode.Format(s.Start)), textStyle.Render(s.Text)))
			b.WriteByte('\n')
		}
	} else {
		b.WriteString(th.Text.Width(w).Render(strings.TrimSpace(cur.tr.Text(false))))
	}
	t.vp.SetContent(strings.TrimRight(b.String(), "\n"))
	if t.query != "" {
		t.applySearch()
	}
}

func (t *transcriptTab) View(w, h int) string {
	th := t.sh.theme
	if t.track < 0 {
		return lipgloss.Place(w, min(h, 8), lipgloss.Center, lipgloss.Center,
			th.Dim.Render("This video has no captions.")+"\n"+th.Faded.Render("YouTube didn't publish manual or auto-generated subtitles."))
	}

	// Header: language switcher + stats.
	track := t.video.Captions[t.track]
	lang := th.PillActive.Render(track.Label())
	if len(t.video.Captions) > 1 {
		arrow := lipgloss.NewStyle().Foreground(th.Accent)
		lang = mark("tr:prev", arrow.Render(" ◂")) + lang + mark("tr:next", arrow.Render("▸ ")) +
			th.Faded.Render(fmt.Sprintf(" %d/%d", t.track+1, len(t.video.Captions)))
	}
	var stats []string
	cur := t.current()
	if cur != nil && cur.tr != nil {
		stats = append(stats,
			fmt.Sprintf("%s words", core.Grouped(int64(cur.tr.WordCount()))),
			fmt.Sprintf("%d lines", len(cur.tr.Segments)))
	}
	header := lang + "   " + th.Faded.Render(strings.Join(stats, " · "))
	ts := "⏱ Timestamps off"
	if t.timestamps {
		ts = "⏱ Timestamps on"
	}
	buttons := buttonRow(
		button(th, "tr:copy", "Copy all", true),
		button(th, "tr:save", "↓ Save ."+string(transcript.Formats[t.format]), false),
		button(th, "tr:fmt", "⇄", false),
		button(th, "tr:ts", ts, false),
		button(th, "tr:search", "⌕ Search", false),
	)
	header = header + "\n" + truncate(buttons, w)

	var body string
	switch {
	case cur == nil:
		body = lipgloss.Place(w, min(h-3, 8), lipgloss.Center, lipgloss.Center, t.spin.View()+th.Dim.Render(" fetching captions…"))
	case cur.err != nil:
		msg := th.Err.Render("✗ " + errText(cur.err))
		if hint := hintFor(cur.err); hint != "" {
			msg += "\n" + th.Faded.Render(hint)
		}
		body = lipgloss.Place(w, min(h-3, 8), lipgloss.Center, lipgloss.Center, msg)
	case len(cur.tr.Segments) == 0:
		body = lipgloss.Place(w, min(h-3, 8), lipgloss.Center, lipgloss.Center, th.Dim.Render("This caption track is empty."))
	default:
		body = t.vp.View()
		if t.vp.TotalLineCount() > t.vp.Height() {
			body = withScrollbar(th, body, t.vp.Height(), t.vp.ScrollPercent(), t.vp.Height()*t.vp.Height()/max(1, t.vp.TotalLineCount()))
		}
	}

	// Footer: search box or status.
	var footer string
	switch {
	case t.searching:
		footer = t.search.View() + th.Faded.Render(fmt.Sprintf("  %d matches", t.matches))
	case t.query != "":
		footer = th.Dim.Render("/ "+t.query) + th.Faded.Render(fmt.Sprintf("  %d matches · n/N to jump · esc to clear", t.matches))
	case cur != nil && cur.tr != nil:
		footer = th.Faded.Render(fmt.Sprintf("%3.0f%%  ·  loaded in %s", t.vp.ScrollPercent()*100, cur.took.Round(10*time.Millisecond)))
	}

	return lipgloss.JoinVertical(lipgloss.Left, header, "", body, footer)
}
