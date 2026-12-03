package tui

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/saral-gupta7/vidlet/internal/core"
	"github.com/saral-gupta7/vidlet/internal/ytdlp"
)

type jobStatus int

const (
	jobRunning jobStatus = iota
	jobDone
	jobFailed
	jobCanceled
)

type job struct {
	id       int
	title    string
	detail   string
	status   jobStatus
	ev       ytdlp.Event
	started  time.Time
	finished time.Time
	path     string
	size     int64
	err      error
	cancel   context.CancelFunc
}

type jobEventMsg struct {
	id int
	ev ytdlp.Event
	ch <-chan tea.Msg
}

type jobDoneMsg struct {
	id   int
	path string
	err  error
}

type animTickMsg struct{}

// jobList owns every download started in this session, across videos.
type jobList struct {
	sh      *shared
	jobs    []*job // newest first
	nextID  int
	frame   int
	ticking bool
}

func (l *jobList) running() int {
	n := 0
	for _, j := range l.jobs {
		if j.status == jobRunning {
			n++
		}
	}
	return n
}

func (l *jobList) start(req core.DownloadRequest, detail string) tea.Cmd {
	l.nextID++
	ctx, cancel := context.WithCancel(l.sh.ctx)
	j := &job{id: l.nextID, title: req.Video.Title, detail: detail, started: time.Now(), cancel: cancel,
		ev: ytdlp.Event{Stage: ytdlp.StageStarting, ETA: -1}}
	l.jobs = append([]*job{j}, l.jobs...)

	ch := make(chan tea.Msg, 32)
	svc := l.sh.svc
	go func() {
		defer cancel()
		path, err := svc.Download(ctx, req, func(ev ytdlp.Event) {
			select { // progress is lossy; never block yt-dlp's output
			case ch <- jobEventMsg{id: j.id, ev: ev, ch: ch}:
			default:
			}
		})
		ch <- jobDoneMsg{id: j.id, path: path, err: err}
		close(ch)
	}()
	return tea.Batch(listen(ch), l.tick())
}

func listen(ch <-chan tea.Msg) tea.Cmd {
	return func() tea.Msg {
		msg, ok := <-ch
		if !ok {
			return nil
		}
		return msg
	}
}

func (l *jobList) tick() tea.Cmd {
	if l.ticking {
		return nil
	}
	l.ticking = true
	return after(80*time.Millisecond, animTickMsg{})
}

func (l *jobList) find(id int) *job {
	for _, j := range l.jobs {
		if j.id == id {
			return j
		}
	}
	return nil
}

// cancelLatest stops the most recent running job.
func (l *jobList) cancelLatest() bool {
	for _, j := range l.jobs {
		if j.status == jobRunning {
			j.cancel()
			return true
		}
	}
	return false
}

// latestDone returns the most recent finished file, if any.
func (l *jobList) latestDone() *job {
	for _, j := range l.jobs {
		if j.status == jobDone {
			return j
		}
	}
	return nil
}

func (l *jobList) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case jobEventMsg:
		if j := l.find(msg.id); j != nil && j.status == jobRunning {
			j.ev = msg.ev
		}
		return listen(msg.ch)

	case jobDoneMsg:
		j := l.find(msg.id)
		if j == nil {
			return nil
		}
		j.finished = time.Now()
		switch {
		case msg.err == nil:
			j.status, j.path = jobDone, msg.path
			if st, err := os.Stat(msg.path); err == nil {
				j.size = st.Size()
			}
			return toast(toastSuccess, "Downloaded "+baseName(msg.path)+"  ·  o open · r reveal")
		case errorsIsCanceled(msg.err):
			j.status = jobCanceled
			return toast(toastInfo, "Download canceled")
		default:
			j.status, j.err = jobFailed, msg.err
			return toastErr(msg.err)
		}

	case animTickMsg:
		l.frame++
		if l.running() == 0 {
			l.ticking = false
			return nil
		}
		return after(80*time.Millisecond, animTickMsg{})
	}
	return nil
}

func errorsIsCanceled(err error) bool {
	return err == context.Canceled || strings.Contains(err.Error(), "context canceled") || strings.Contains(err.Error(), "signal: killed")
}

// nativeProgress maps running jobs onto the terminal's own progress
// indicator (tab/dock progress in Ghostty, iTerm2, Windows Terminal…).
func (l *jobList) nativeProgress() (*tea.ProgressBar, bool) {
	var sum float64
	n := 0
	indeterminate := false
	for _, j := range l.jobs {
		if j.status != jobRunning {
			continue
		}
		n++
		if p := j.ev.Percent(); p >= 0 && j.ev.Stage == ytdlp.StageDownloading {
			sum += p
		} else {
			indeterminate = true
		}
	}
	if n == 0 {
		return nil, false
	}
	if indeterminate {
		return tea.NewProgressBar(tea.ProgressBarIndeterminate, 0), true
	}
	return tea.NewProgressBar(tea.ProgressBarDefault, int(sum/float64(n)*100)), true
}

// ---- rendering --------------------------------------------------------------------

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

// bar renders a determinate gradient progress bar.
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

// shimmer renders an indeterminate bar: a gradient segment sliding back and forth.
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
