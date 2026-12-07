package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/saral-gupta7/vidlet/internal/core"
	"github.com/saral-gupta7/vidlet/internal/timecode"
)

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
		end = 0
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
