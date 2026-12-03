package tui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/saral-gupta7/vidlet/internal/core"
	"github.com/saral-gupta7/vidlet/internal/timecode"
)

// infoField is one copyable piece of metadata.
type infoField struct {
	label  string
	value  string // one-line display value
	copy   string // what goes on the clipboard
	detail string // full text for the detail pane ("" = same as copy)
}

type infoKeys struct{ Move, Copy, Save, Open, Link, Scroll key.Binding }

type infoTab struct {
	sh     *shared
	video  *core.Video
	fields []infoField
	cursor int
	offset int // first visible row of the list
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

func buildFields(v *core.Video) []infoField {
	var fs []infoField
	add := func(label, value, copy, detail string) {
		if copy == "" {
			return
		}
		fs = append(fs, infoField{label: label, value: value, copy: copy, detail: detail})
	}
	oneLine := func(s string) string { return strings.Join(strings.Fields(s), " ") }

	add("Title", v.Title, v.Title, "")
	add("URL", v.URL, v.URL, "")
	add("Video ID", v.ID, v.ID, "")
	ch := v.Channel
	if v.Verified {
		ch += " ✓"
	}
	chDetail := v.Channel
	if v.ChannelURL != "" {
		chDetail += "\n" + v.ChannelURL
	}
	add("Channel", ch, v.Channel, chDetail)
	if v.ChannelURL != "" {
		add("Channel URL", v.ChannelURL, v.ChannelURL, "")
	}
	if !v.Uploaded.IsZero() {
		add("Uploaded", v.Uploaded.Format("Mon, 2 Jan 2006"), v.Uploaded.Format("2006-01-02"), "")
	}
	if v.Duration > 0 {
		d := timecode.Format(v.Duration)
		add("Duration", d, d, fmt.Sprintf("%s (%.0f seconds)", d, v.Duration))
	}
	for _, n := range []struct {
		label string
		p     *int64
	}{{"Views", v.Views}, {"Likes", v.Likes}, {"Comments", v.Comments}, {"Subscribers", v.Subscribers}} {
		if n.p != nil {
			add(n.label, core.Grouped(*n.p), strconv.FormatInt(*n.p, 10), "")
		}
	}
	if len(v.Categories) > 0 {
		c := strings.Join(v.Categories, ", ")
		add("Category", c, c, "")
	}
	if len(v.Heights) > 0 {
		hs := make([]string, len(v.Heights))
		for i, h := range v.Heights {
			hs[i] = fmt.Sprintf("%dp", h)
		}
		q := strings.Join(hs, " ")
		add("Quality", q, q, "")
	}
	if len(v.Captions) > 0 {
		cs := make([]string, len(v.Captions))
		for i, c := range v.Captions {
			cs[i] = c.Label()
		}
		add("Captions", strings.Join(cs, ", "), strings.Join(cs, ", "), strings.Join(cs, "\n"))
	}
	if len(v.Tags) > 0 {
		tags := make([]string, len(v.Tags))
		for i, tg := range v.Tags {
			tags[i] = "#" + strings.ReplaceAll(tg, " ", "")
		}
		add("Tags", fmt.Sprintf("%d · %s", len(v.Tags), strings.Join(tags, " ")), strings.Join(v.Tags, ", "), strings.Join(tags, "  "))
	}
	if len(v.Chapters) > 0 {
		var b strings.Builder
		for _, c := range v.Chapters {
			fmt.Fprintf(&b, "%s %s\n", timecode.Format(c.Start), c.Title)
		}
		list := strings.TrimSpace(b.String())
		add("Chapters", fmt.Sprintf("%d · %s", len(v.Chapters), oneLine(list)), list, "")
	}
	if d := strings.TrimSpace(v.Description); d != "" {
		add("Description", oneLine(d), d, "")
	}
	if len(v.Raw) > 0 {
		var buf bytes.Buffer
		if json.Indent(&buf, v.Raw, "", "  ") == nil {
			add("Raw JSON", "everything yt-dlp knows · "+core.HumanBytes(int64(len(v.Raw))), buf.String(), "")
		}
	}
	return fs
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

func (t *infoTab) View(w, h int) string {
	th := t.sh.theme
	if len(t.fields) == 0 {
		return th.Dim.Render("No metadata.")
	}
	lw, lh := t.listSize()

	// ---- list of fields, each with a copy chip
	var rows []string
	end := min(len(t.fields), t.offset+lh)
	for i := t.offset; i < end; i++ {
		f := t.fields[i]
		id := strconv.Itoa(i)
		sel := i == t.cursor

		chip := th.Chip.Render("copy")
		if _, ok := t.copied[i]; ok {
			chip = th.OK.Render("✓ copied")
		} else if sel {
			chip = th.ChipActive.Render("copy")
		}
		chip = mark("info:copy:"+id, lipgloss.NewStyle().Width(8).Align(lipgloss.Right).Render(chip))

		marker := "  "
		label := th.Label.Render(f.label)
		if sel {
			marker = lipgloss.NewStyle().Foreground(th.Accent).Bold(true).Render("▸ ")
			label = lipgloss.NewStyle().Foreground(th.Accent).Width(12).Render(f.label)
		}
		value := th.Text.Render(truncate(f.value, max(1, lw-2-12-9-1)))
		left := lipgloss.NewStyle().Width(lw - 9).MaxWidth(lw - 9).Render(marker + label + value)
		row := left + " " + chip
		if sel {
			row = th.RowSelected.Width(lw).Render(row)
		}
		rows = append(rows, mark("info:row:"+id, row))
	}
	list := mark("info:list", lipgloss.NewStyle().Width(lw).Render(strings.Join(rows, "\n")))
	if len(t.fields) > lh {
		pct := float64(t.offset) / float64(max(1, len(t.fields)-lh))
		list = withScrollbar(th, list, lh, pct, lh*lh/len(t.fields))
	}

	// ---- detail pane with actions
	f := t.fields[t.cursor]
	dw, _ := t.detailSize()
	actions := buttonRow(
		button(th, "info:btn:copy", "Copy "+strings.ToLower(f.label), true),
		button(th, "info:btn:json", "↓ JSON", false),
		button(th, "info:btn:open", "↗ YouTube", false),
	)
	if lipgloss.Width(actions) > dw {
		actions = buttonRow(button(th, "info:btn:copy", "Copy", true), button(th, "info:btn:json", "↓ JSON", false))
	}
	body := t.detail.View()
	if t.detail.TotalLineCount() > t.detail.Height() {
		body = withScrollbar(th, body, t.detail.Height(), t.detail.ScrollPercent(),
			t.detail.Height()*t.detail.Height()/max(1, t.detail.TotalLineCount()))
	}
	detail := lipgloss.JoinVertical(lipgloss.Left, actions, "", body)

	if t.wide() {
		sep := lipgloss.NewStyle().Foreground(th.Border).Render(strings.TrimRight(strings.Repeat("│\n", h), "\n"))
		return lipgloss.JoinHorizontal(lipgloss.Top, list, " ", sep, " ", detail)
	}
	return lipgloss.JoinVertical(lipgloss.Left, list, "", detail)
}

// withScrollbar draws a thin scrollbar to the right of content.
func withScrollbar(th *Theme, content string, height int, pct float64, thumb int) string {
	thumb = clamp(thumb, 1, height)
	start := int(pct * float64(height-thumb))
	var bar strings.Builder
	for i := 0; i < height; i++ {
		if i >= start && i < start+thumb {
			bar.WriteString(lipgloss.NewStyle().Foreground(th.Muted).Render("┃"))
		} else {
			bar.WriteString(lipgloss.NewStyle().Foreground(th.Border).Render("│"))
		}
		if i < height-1 {
			bar.WriteByte('\n')
		}
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, content, " ", bar.String())
}
