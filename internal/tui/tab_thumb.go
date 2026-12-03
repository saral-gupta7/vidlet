package tui

import (
	"context"
	"errors"
	"fmt"
	"image"
	"strconv"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/saral-gupta7/vidlet/internal/core"
)

type thumbFetchedMsg struct {
	videoID string
	key     string
	data    []byte
	img     image.Image
	err     error
}

type thumbState struct {
	loading bool
	data    []byte
	img     image.Image
	err     error
}

type thumbKeys struct{ Up, Down, Save, Open, Copy key.Binding }

const thumbListW = 30

type thumbTab struct {
	sh     *shared
	video  *core.Video
	cursor int
	states map[string]*thumbState
	spin   spinner.Model
	keys   thumbKeys
	saved  map[string]string // variant key → saved path
	width  int
	height int

	cacheKey string // memoised half-block render
	cacheOut string
}

func newThumbTab(sh *shared, v *core.Video) *thumbTab {
	t := &thumbTab{
		sh: sh, video: v, states: map[string]*thumbState{}, saved: map[string]string{},
		spin: spinner.New(spinner.WithSpinner(spinner.MiniDot)),
		keys: thumbKeys{
			Up:   bind("↑↓", "size", "up", "k"),
			Down: bind("", "", "down", "j"),
			Save: bind("enter", "save", "enter", "s"),
			Open: bind("o", "open", "o"),
			Copy: bind("y", "copy url", "y"),
		},
	}
	t.ApplyTheme()
	return t
}

func (t *thumbTab) Title() string                    { return "Thumbnail" }
func (t *thumbTab) CapturesKey(tea.KeyPressMsg) bool { return false }
func (t *thumbTab) ApplyTheme()                      { t.spin.Style = lipgloss.NewStyle().Foreground(t.sh.theme.Accent) }
func (t *thumbTab) Help() []key.Binding {
	return []key.Binding{t.keys.Up, t.keys.Save, t.keys.Open, t.keys.Copy}
}

func (t *thumbTab) Resize(w, h int) tea.Cmd {
	t.width, t.height = w, h
	return t.syncImage()
}

func (t *thumbTab) variant() core.ThumbnailVariant { return core.ThumbnailVariants[t.cursor] }

func (t *thumbTab) Activate() tea.Cmd { return tea.Batch(t.fetch(t.variant()), t.syncImage()) }

// previewBox is the cell area available for the image.
func (t *thumbTab) previewBox() (int, int) {
	return max(4, t.width-thumbListW-2), max(2, t.height-1)
}

func imageID(variant int) int { return 200 + variant }

// syncImage uploads the current thumbnail to the terminal (kitty mode only)
// at the size it will be shown.
func (t *thumbTab) syncImage() tea.Cmd {
	if t.sh.opts.Images != ImagesKitty || t.width == 0 {
		return nil
	}
	st := t.states[t.variant().Key]
	if st == nil || st.img == nil {
		return nil
	}
	bw, bh := t.previewBox()
	cols, rows := fitCells(st.img, bw, bh)
	if seq := t.sh.images.ensure(imageID(t.cursor), st.img, cols, rows); seq != "" {
		return tea.Raw(seq)
	}
	return nil
}

func (t *thumbTab) fetch(tv core.ThumbnailVariant) tea.Cmd {
	if st, ok := t.states[tv.Key]; ok && (st.loading || st.data != nil || st.err != nil) {
		return nil
	}
	t.states[tv.Key] = &thumbState{loading: true}
	sh, id := t.sh, t.video.ID
	return tea.Batch(t.spin.Tick, func() tea.Msg {
		ctx, cancel := context.WithTimeout(sh.ctx, 30*time.Second)
		defer cancel()
		data, err := sh.svc.Thumbnail(ctx, id, tv)
		msg := thumbFetchedMsg{videoID: id, key: tv.Key, data: data, err: err}
		if err == nil {
			msg.img, msg.err = decodeImage(data)
		}
		return msg
	})
}

func (t *thumbTab) selectVariant(i int) tea.Cmd {
	t.cursor = clamp(i, 0, len(core.ThumbnailVariants)-1)
	return tea.Batch(t.fetch(t.variant()), t.syncImage())
}

func (t *thumbTab) Update(msg tea.Msg) (tab, tea.Cmd) {
	switch msg := msg.(type) {
	case thumbFetchedMsg:
		if msg.videoID != t.video.ID {
			return t, nil
		}
		t.states[msg.key] = &thumbState{data: msg.data, img: msg.img, err: msg.err}
		return t, t.syncImage()

	case spinner.TickMsg:
		for _, st := range t.states {
			if st.loading {
				var cmd tea.Cmd
				t.spin, cmd = t.spin.Update(msg)
				return t, cmd
			}
		}
		return t, nil

	case tea.MouseWheelMsg:
		if msg.Button == tea.MouseWheelUp {
			return t, t.selectVariant(t.cursor - 1)
		}
		return t, t.selectVariant(t.cursor + 1)

	case tea.MouseClickMsg:
		for i := range core.ThumbnailVariants {
			if hit(msg, "thumb:row:"+strconv.Itoa(i)) {
				return t, t.selectVariant(i)
			}
		}
		switch {
		case hit(msg, "thumb:save"):
			return t, t.save()
		case hit(msg, "thumb:open"):
			return t, t.open()
		case hit(msg, "thumb:copy"):
			return t, t.copyURL()
		}

	case tea.KeyPressMsg:
		switch {
		case key.Matches(msg, t.keys.Up):
			return t, t.selectVariant(t.cursor - 1)
		case key.Matches(msg, t.keys.Down):
			return t, t.selectVariant(t.cursor + 1)
		case key.Matches(msg, t.keys.Save):
			return t, t.save()
		case key.Matches(msg, t.keys.Open):
			return t, t.open()
		case key.Matches(msg, t.keys.Copy):
			return t, t.copyURL()
		}
	}
	return t, nil
}

func (t *thumbTab) open() tea.Cmd {
	if p, ok := t.saved[t.variant().Key]; ok {
		if err := core.Open(p); err != nil {
			return toastErr(err)
		}
		return nil
	}
	if err := core.Open(t.variant().URL(t.video.ID)); err != nil {
		return toastErr(err)
	}
	return toast(toastInfo, "Opened image in browser")
}

func (t *thumbTab) copyURL() tea.Cmd {
	return copyText("thumb", "image URL", t.variant().URL(t.video.ID))
}

func (t *thumbTab) save() tea.Cmd {
	tv := t.variant()
	st := t.states[tv.Key]
	if st == nil || st.loading {
		return toast(toastInfo, "Still loading…")
	}
	if st.err != nil {
		return toastErr(st.err)
	}
	path, err := core.WriteFile(t.sh.opts.OutDir, core.SafeName(t.video.Title)+" ["+t.video.ID+"] "+tv.Key+".jpg", st.data)
	if err != nil {
		return toastErr(err)
	}
	t.saved[tv.Key] = path
	return toast(toastSuccess, "Saved "+baseName(path))
}

func (t *thumbTab) View(w, h int) string {
	th := t.sh.theme

	var rows []string
	rows = append(rows, th.Section.Render("Size"), "")
	for i, tv := range core.ThumbnailVariants {
		st := t.states[tv.Key]
		status := " "
		switch {
		case st == nil:
		case st.loading:
			status = t.spin.View()
		case errors.Is(st.err, core.ErrThumbnailMissing):
			status = th.Faded.Render("n/a")
		case st.err != nil:
			status = th.Err.Render("!")
		case t.saved[tv.Key] != "":
			status = th.OK.Render("✓")
		}
		label := lipgloss.NewStyle().Width(10).Render(tv.Label)
		dims := fmt.Sprintf("%4d×%-4d", tv.Width, tv.Height)
		var line string
		if i == t.cursor {
			line = lipgloss.NewStyle().Foreground(th.Accent).Bold(true).Render("▸ ") + th.Title.Render(label) + " " + th.Dim.Render(dims) + " " + status
		} else {
			line = "  " + th.Dim.Render(label+" "+dims) + " " + status
		}
		rows = append(rows, mark("thumb:row:"+strconv.Itoa(i), lipgloss.NewStyle().Width(thumbListW-2).Render(line)))
	}
	rows = append(rows, "",
		buttonRow(button(th, "thumb:save", "↓ Save", true), button(th, "thumb:open", "↗ Open", false)),
		"",
		button(th, "thumb:copy", "Copy URL", false),
		"", th.Faded.Render("JPEG · i.ytimg.com"))
	if t.sh.opts.Images == ImagesBlocks {
		rows = append(rows, th.Faded.Render("preview: blocks"))
	}
	if p := t.saved[t.variant().Key]; p != "" {
		rows = append(rows, "", th.OK.Render("Saved"), th.Faded.Width(thumbListW-2).Render(prettyPath(p)))
	}
	list := lipgloss.NewStyle().Width(thumbListW).Render(lipgloss.JoinVertical(lipgloss.Left, rows...))
	return lipgloss.JoinHorizontal(lipgloss.Top, list, "  ", t.preview())
}

func (t *thumbTab) preview() string {
	th := t.sh.theme
	bw, bh := t.previewBox()
	tv := t.variant()
	st := t.states[tv.Key]
	center := func(s string) string { return lipgloss.Place(bw, min(bh, 12), lipgloss.Center, lipgloss.Center, s) }
	switch {
	case st == nil || st.loading:
		return center(t.spin.View() + th.Dim.Render(" loading preview"))
	case errors.Is(st.err, core.ErrThumbnailMissing):
		return center(th.Dim.Render("YouTube has no "+tv.Label+" thumbnail for this video.") + "\n" +
			th.Faded.Render("Try a smaller size."))
	case st.err != nil:
		return center(th.Err.Render(errText(st.err)))
	}

	b := st.img.Bounds()
	caption := th.Faded.Render(fmt.Sprintf("%d×%d · %s", b.Dx(), b.Dy(), humanSize(len(st.data))))

	if t.sh.opts.Images == ImagesKitty {
		cols, rows := fitCells(st.img, bw, bh)
		return kittyPlaceholders(imageID(t.cursor), cols, rows) + "\n" + caption
	}
	key := fmt.Sprintf("%s/%d/%d", tv.Key, bw, bh)
	if key != t.cacheKey {
		t.cacheKey = key
		t.cacheOut = renderBlocks(st.img, bw, bh)
	}
	return t.cacheOut + "\n" + caption
}

func humanSize(n int) string { return core.HumanBytes(int64(n)) }
