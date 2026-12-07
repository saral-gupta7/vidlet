package tui

import (
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/saral-gupta7/vidlet/internal/core"
	"github.com/saral-gupta7/vidlet/internal/ytdlp"
)

var spinFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

func (l *jobList) View(width, maxJobs int) string {
	th := l.sh.theme
	if len(l.jobs) == 0 {
		return th.Faded.Render("Nothing downloaded yet.")
	}
	var rows []string
	for i, j := range l.jobs {
		if i >= maxJobs {
			rows = append(rows, th.Faded.Render(fmt.Sprintf("  + %d more", len(l.jobs)-maxJobs)))
			break
		}
		rows = append(rows, l.jobView(j, width))
	}
	return strings.Join(rows, "\n")
}

func (l *jobList) jobView(j *job, width int) string {
	th := l.sh.theme
	title := truncate(j.title, max(10, width-lipgloss.Width(j.detail)-22))
	switch j.status {
	case jobDone:
		took := j.finished.Sub(j.started).Round(100 * time.Millisecond)
		id := fmt.Sprint(j.id)
		chips := mark("job:open:"+id, th.ChipActive.Render("▶ open")) + "  " +
			mark("job:reveal:"+id, th.Dim.Render("⌕ reveal")) + "  " +
			mark("job:copy:"+id, th.Dim.Render("path"))
		line1 := th.OK.Render("✓ ") + th.Text.Render(truncate(baseName(j.path), max(10, width-lipgloss.Width(chips)-5))) + "   " + chips
		line2 := "  " + th.Faded.Render(fmt.Sprintf("%s · %s · %s", core.HumanBytes(j.size), took, prettyPath(j.path)))
		return truncate(line1, width) + "\n" + truncate(line2, width)
	case jobFailed:
		return th.Err.Render("✗ ") + th.Text.Render(title) + th.Faded.Render("  "+j.detail) + "\n  " +
			th.Err.Render(truncate(errText(j.err), width-4))
	case jobCanceled:
		return th.Faded.Render("○ "+title+"  "+j.detail) + "\n  " + th.Faded.Render("canceled")
	}

	spin := lipgloss.NewStyle().Foreground(th.Accent).Render(spinFrames[l.frame%len(spinFrames)])
	line1 := spin + " " + th.Text.Render(title) + th.Faded.Render("  "+j.detail) + "   " +
		mark(fmt.Sprintf("job:cancel:%d", j.id), th.Err.Render("✕ cancel"))

	barW := clamp(width-34, 10, 48)
	ev := j.ev
	var bar, info string
	elapsed := time.Since(j.started).Round(time.Second)
	switch {
	case ev.Stage == ytdlp.StageDownloading && ev.Percent() >= 0:
		bar = l.bar(barW, ev.Percent())
		info = fmt.Sprintf("%3.0f%%", ev.Percent()*100)
		if ev.Speed > 0 {
			info += "  " + core.HumanBytes(int64(ev.Speed)) + "/s"
		}
		if ev.ETA >= 0 {
			info += fmt.Sprintf("  %ds left", ev.ETA)
		}
	case ev.Stage == ytdlp.StageProcessing:
		bar = l.shimmer(barW)
		info = ev.Message + "  " + elapsed.String()
	default:
		bar = l.shimmer(barW)
		label := "fetching"
		if ev.Downloaded > 0 {
			label = core.HumanBytes(ev.Downloaded)
		}
		info = label + "  " + elapsed.String()
	}
	return line1 + "\n  " + bar + "  " + th.Dim.Render(info)
}

func (l *jobList) bar(w int, pct float64) string {
	th := l.sh.theme
	filled := int(pct * float64(w))
	colors := lipgloss.Blend1D(max(1, w), th.Accent, th.Accent2)
	var b strings.Builder
	for i := 0; i < w; i++ {
		if i < filled {
			b.WriteString(lipgloss.NewStyle().Foreground(colors[i]).Render("━"))
		} else {
			b.WriteString(lipgloss.NewStyle().Foreground(th.Border).Render("━"))
		}
	}
	return b.String()
}

func (l *jobList) shimmer(w int) string {
	th := l.sh.theme
	seg := max(4, w/4)
	span := w - seg
	pos := l.frame % (2 * max(1, span))
	if pos > span {
		pos = 2*span - pos
	}
	colors := lipgloss.Blend1D(seg, th.Accent, th.Accent2)
	var b strings.Builder
	for i := 0; i < w; i++ {
		if i >= pos && i < pos+seg {
			b.WriteString(lipgloss.NewStyle().Foreground(colors[i-pos]).Render("━"))
		} else {
			b.WriteString(lipgloss.NewStyle().Foreground(th.Border).Render("━"))
		}
	}
	return b.String()
}
