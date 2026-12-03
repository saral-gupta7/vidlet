package tui

import (
	"context"
	"image"
	"errors"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/saral-gupta7/vidlet/internal/core"
	"github.com/saral-gupta7/vidlet/internal/transcript"
	"github.com/saral-gupta7/vidlet/internal/ytdlp"
)

func fakeVideo() *core.Video {
	n := int64(450_043_339)
	return &core.Video{
		ID: "jNQXAC9IVRw", Title: strings.Repeat("A very long video title that keeps going ", 4),
		Channel: "jawed", Verified: true, Duration: 3723, Views: &n,
		Uploaded:    time.Date(2005, 4, 24, 0, 0, 0, 0, time.UTC),
		Description: strings.Repeat("Line of description text.\n", 40),
		Tags:        []string{"zoo", "elephants"},
		Chapters:    []core.Chapter{{Title: "Intro", Start: 0, End: 5}, {Title: "Middle", Start: 5, End: 3723}},
		Heights:     []int{2160, 1080, 720, 360},
		URL:         "https://www.youtube.com/watch?v=jNQXAC9IVRw",
	}
}

// TestRenderAllScreens renders every screen and tab at several sizes and
// checks nothing panics or overflows the terminal width/height.
func TestRenderAllScreens(t *testing.T) {
	enableZones()
	sizes := [][2]int{{120, 40}, {80, 24}, {60, 18}, {40, 12}}
	themes := ThemeNames()
	for n, size := range sizes {
		w, h := size[0], size[1]
		ctx, cancel := context.WithCancel(context.Background())
		mode := ImagesBlocks
		if n%2 == 1 {
			mode = ImagesKitty
		}
		m := newModel(ctx, cancel, core.NewService(&ytdlp.Client{Bin: "false"}),
			Options{OutDir: "/tmp/vidlet-test", Theme: themes[n%len(themes)], Images: mode})
		m.Update(tea.WindowSizeMsg{Width: w, Height: h})
		check(t, "home", m, w, h)

		m.Update(resolvedMsg{err: errors.New("boom")})
		check(t, "home-error", m, w, h)

		v := fakeVideo()
		m.Update(resolvedMsg{video: v})
		if m.screen != screenVideo {
			t.Fatal("expected video screen")
		}
		// Feed a transcript and a finished + running job so those views render too.
		m.Update(transcriptLoadedMsg{videoID: v.ID, trackKey: "en", tr: &transcript.Transcript{
			Segments: []transcript.Segment{{Start: 1, End: 2, Text: strings.Repeat("word ", 60)}},
		}})
		m.sh.jobs.jobs = []*job{
			{id: 1, title: v.Title, detail: "clip · mp4", status: jobRunning, started: time.Now(),
				ev: ytdlp.Event{Stage: ytdlp.StageDownloading, Downloaded: 50, Total: 100, Speed: 1 << 20, ETA: 3}},
			{id: 2, title: v.Title, detail: "mp3", status: jobDone, path: "/tmp/x/" + v.Title + ".mp3", size: 1234},
			{id: 3, title: v.Title, detail: "mp4", status: jobFailed, err: errors.New("network down")},
		}
		for i := range m.video.tabs {
			m.video.setTab(i)
			check(t, m.video.tabs[i].Title(), m, w, h)
		}
		// Thumbnail with a decoded image in both render modes.
		img := image.NewRGBA(image.Rect(0, 0, 480, 360))
		m.video.setTab(1)
		m.Update(thumbFetchedMsg{videoID: v.ID, key: core.ThumbnailVariants[0].Key, data: []byte{1}, img: img})
		check(t, "thumb-image", m, w, h)

		m.Update(toastMsg{text: strings.Repeat("long toast ", 20), kind: toastError})
		check(t, "toast", m, w, h)

		m.openPicker()
		for range themes {
			m.updatePicker(tea.KeyPressMsg{Code: tea.KeyDown})
			check(t, "picker", m, w, h)
		}
		cancel()
	}
}

func check(t *testing.T, name string, m *Model, w, h int) {
	t.Helper()
	out := m.View().Content
	lines := strings.Split(out, "\n")
	if len(lines) > h {
		t.Errorf("%s @%dx%d: %d lines > height", name, w, h, len(lines))
	}
	for i, l := range lines {
		if lw := lipgloss.Width(l); lw > w {
			t.Errorf("%s @%dx%d: line %d is %d wide: %q", name, w, h, i, lw, ansi.Strip(l))
			break
		}
	}
}

func TestKittyPlaceholderWidth(t *testing.T) {
	s := kittyPlaceholders(201, 7, 3)
	for i, line := range strings.Split(s, "\n") {
		if w := lipgloss.Width(line); w != 7 {
			t.Errorf("line %d width = %d, want 7", i, w)
		}
	}
}

func TestThemesComplete(t *testing.T) {
	for _, n := range ThemeNames() {
		for _, dark := range []bool{true, false} {
			th := NewTheme(n, dark)
			if th.Name != n || th.Accent == nil || th.Fg == nil {
				t.Errorf("theme %s dark=%v incomplete", n, dark)
			}
		}
	}
}
