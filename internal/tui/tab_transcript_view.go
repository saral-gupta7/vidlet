package tui

import (
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/saral-gupta7/vidlet/internal/core"
	"github.com/saral-gupta7/vidlet/internal/timecode"
	"github.com/saral-gupta7/vidlet/internal/transcript"
)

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
