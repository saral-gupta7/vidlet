package tui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/textinput"
	"charm.land/lipgloss/v2"

	"github.com/saral-gupta7/vidlet/internal/timecode"
)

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
