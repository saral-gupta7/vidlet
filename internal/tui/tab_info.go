package tui

import (
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"

	"github.com/saral-gupta7/vidlet/internal/core"
)

type infoKeys struct{ Move, Copy, Save, Open, Link, Scroll key.Binding }

type infoTab struct {
	sh     *shared
	video  *core.Video
	fields []infoField
	cursor int
	offset int
	copied map[int]time.Time
	detail viewport.Model
	keys   infoKeys
	width  int
	height int
}

type clearCopiedMsg struct{}

func newInfoTab(sh *shared, v *core.Video) *infoTab {
	vp := viewport.New()
	vp.KeyMap = scrollKeys()
	vp.KeyMap.Up.SetEnabled(false) // ↑↓ move the selection instead
	vp.KeyMap.Down.SetEnabled(false)
	vp.MouseWheelEnabled = true
	t := &infoTab{sh: sh, video: v, detail: vp, copied: map[int]time.Time{}, keys: infoKeys{
		Move:   bind("↑↓", "select", "up", "down", "k", "j"),
		Copy:   bind("enter/c", "copy", "enter", "c"),
		Scroll: bind("pgup/pgdn", "scroll", "pgup", "pgdown"),
		Save:   bind("s", "save json", "s"),
		Open:   bind("o", "open", "o"),
		Link:   bind("y", "copy link", "y"),
	}}
	t.fields = buildFields(v)
	return t
}

func (t *infoTab) Title() string                    { return "Info" }
func (t *infoTab) Activate() tea.Cmd                { return nil }
func (t *infoTab) CapturesKey(tea.KeyPressMsg) bool { return false }
func (t *infoTab) ApplyTheme()                      { t.syncDetail() }
func (t *infoTab) Help() []key.Binding {
	return []key.Binding{t.keys.Move, t.keys.Copy, t.keys.Scroll, t.keys.Save, t.keys.Open}
}

// Wide terminals get list | detail side by side; narrow ones stack them.
func (t *infoTab) wide() bool { return t.width >= 96 }

func (t *infoTab) listSize() (int, int) {
	if t.wide() {
		return min(64, t.width*11/20), max(1, t.height)
	}
	return max(10, t.width-2), max(3, min(len(t.fields), t.height/2))
}

func (t *infoTab) detailSize() (int, int) {
	lw, lh := t.listSize()
	if t.wide() {
		return t.width - lw - 5, max(1, t.height-2) // buttons row + gap
	}
	return t.width, max(1, t.height-lh-3)
}

func (t *infoTab) Resize(w, h int) tea.Cmd {
	t.width, t.height = w, h
	dw, dh := t.detailSize()
	t.detail.SetWidth(max(1, dw-2))
	t.detail.SetHeight(max(1, dh))
	t.syncDetail()
	t.selectRow(t.cursor)
	return nil
}

func (t *infoTab) syncDetail() {
	if t.width == 0 || len(t.fields) == 0 {
		return
	}
	f := t.fields[t.cursor]
	d := f.detail
	if d == "" {
		d = f.copy
	}
	// Word-wrap ourselves: the viewport's soft wrap breaks mid-word.
	t.detail.SetContent(t.sh.theme.Text.Width(max(10, t.detail.Width())).Render(d))
	t.detail.GotoTop()
}

func (t *infoTab) selectRow(i int) {
	if len(t.fields) == 0 {
		return
	}
	i = clamp(i, 0, len(t.fields)-1)
	if i != t.cursor {
		t.cursor = i
		t.syncDetail()
	}
	_, lh := t.listSize()
	if t.cursor < t.offset {
		t.offset = t.cursor
	}
	if t.cursor >= t.offset+lh {
		t.offset = t.cursor - lh + 1
	}
	t.offset = clamp(t.offset, 0, max(0, len(t.fields)-lh))
}

func (t *infoTab) copyField(i int) tea.Cmd {
	if i < 0 || i >= len(t.fields) {
		return nil
	}
	f := t.fields[i]
	return copyText("info:"+strconv.Itoa(i), strings.ToLower(f.label), f.copy)
}

func (t *infoTab) saveJSON() tea.Cmd {
	path, err := t.sh.svc.SaveMetadata(t.video, t.sh.opts.OutDir)
	if err != nil {
		return toastErr(err)
	}
	return toast(toastSuccess, "Saved "+baseName(path))
}

func (t *infoTab) openVideo() tea.Cmd {
	if err := core.Open(t.video.URL); err != nil {
		return toastErr(err)
	}
	return toast(toastInfo, "Opened in browser")
}

func (t *infoTab) Update(msg tea.Msg) (tab, tea.Cmd) {
	switch msg := msg.(type) {
	case copiedMsg:
		if i, err := strconv.Atoi(strings.TrimPrefix(msg.key, "info:")); err == nil && strings.HasPrefix(msg.key, "info:") {
			t.copied[i] = time.Now()
			return t, after(1600*time.Millisecond, clearCopiedMsg{})
		}
		return t, nil
	case clearCopiedMsg:
		for i, at := range t.copied {
			if time.Since(at) > 1500*time.Millisecond {
				delete(t.copied, i)
			}
		}
		return t, nil

	case tea.MouseClickMsg:
		for i := range t.fields {
			id := strconv.Itoa(i)
			if hit(msg, "info:copy:"+id) {
				t.selectRow(i)
				return t, t.copyField(i)
			}
			if hit(msg, "info:row:"+id) {
				t.selectRow(i)
				return t, nil
			}
		}
		switch {
		case hit(msg, "info:btn:copy"):
			return t, t.copyField(t.cursor)
		case hit(msg, "info:btn:json"):
			return t, t.saveJSON()
		case hit(msg, "info:btn:open"):
			return t, t.openVideo()
		}
		return t, nil

	case tea.MouseWheelMsg:
		if hit(msg, "info:list") {
			if msg.Button == tea.MouseWheelUp {
				t.selectRow(t.cursor - 1)
			} else {
				t.selectRow(t.cursor + 1)
			}
			return t, nil
		}
		var cmd tea.Cmd
		t.detail, cmd = t.detail.Update(msg)
		return t, cmd

	case tea.KeyPressMsg:
		switch msg.String() {
		case "up", "k":
			t.selectRow(t.cursor - 1)
			return t, nil
		case "down", "j":
			t.selectRow(t.cursor + 1)
			return t, nil
		case "home", "g":
			t.selectRow(0)
			return t, nil
		case "end", "G":
			t.selectRow(len(t.fields) - 1)
			return t, nil
		}
		switch {
		case key.Matches(msg, t.keys.Copy):
			return t, t.copyField(t.cursor)
		case key.Matches(msg, t.keys.Save):
			return t, t.saveJSON()
		case key.Matches(msg, t.keys.Open):
			return t, t.openVideo()
		case key.Matches(msg, t.keys.Link):
			return t, copyText("link", "link", t.video.URL)
		}
		var cmd tea.Cmd
		t.detail, cmd = t.detail.Update(msg)
		return t, cmd
	}
	return t, nil
}
