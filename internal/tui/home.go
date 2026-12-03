package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/saral-gupta7/vidlet/internal/core"
	"github.com/saral-gupta7/vidlet/internal/timecode"
	"github.com/saral-gupta7/vidlet/internal/youtube"
)

// homeModel is the landing screen: a single input for a URL plus the videos
// opened earlier in this session.
type homeModel struct {
	sh      *shared
	input   textinput.Model
	spin    spinner.Model
	loading bool
	started time.Time
	err     error
	recent  []*core.Video
	cursor  int // -1 = input focused, otherwise index into recent
	// escAction describes what esc does ("quit", or "back" when a video is open).
	escAction string
}

func newHome(sh *shared) homeModel {
	ti := textinput.New()
	ti.Placeholder = "Paste a YouTube link or video ID"
	ti.Prompt = "› "
	ti.CharLimit = 2048
	ti.Focus()
	h := homeModel{sh: sh, input: ti, cursor: -1, escAction: "quit"}
	h.applyTheme()
	h.spin = spinner.New(spinner.WithSpinner(spinner.MiniDot))
	return h
}

func (h *homeModel) applyTheme() {
	t := h.sh.theme
	s := textinput.DefaultStyles(t.IsDark)
	s.Focused.Prompt = lipgloss.NewStyle().Foreground(t.Accent).Bold(true)
	s.Focused.Text = t.Text
	s.Focused.Placeholder = t.Faded
	s.Blurred = s.Focused
	s.Cursor.Color = t.Accent
	h.input.SetStyles(s)
	h.spin.Style = lipgloss.NewStyle().Foreground(t.Accent)
}

func (h homeModel) Init() tea.Cmd { return textinput.Blink }

func (h *homeModel) remember(v *core.Video) {
	for i, r := range h.recent {
		if r.ID == v.ID {
			h.recent = append(h.recent[:i], h.recent[i+1:]...)
			break
		}
	}
	h.recent = append([]*core.Video{v}, h.recent...)
	if len(h.recent) > 6 {
		h.recent = h.recent[:6]
	}
}

func (h *homeModel) reset() tea.Cmd {
	h.input.Reset()
	h.loading, h.err, h.cursor = false, nil, -1
	return h.input.Focus()
}

func (h homeModel) resolve(input string) (homeModel, tea.Cmd) {
	input = strings.TrimSpace(input)
	if input == "" {
		return h, nil
	}
	if _, err := youtube.ParseVideoID(input); err != nil {
		h.err = err
		return h, nil
	}
	h.loading, h.err, h.started = true, nil, time.Now()
	sh := h.sh
	return h, tea.Batch(h.spin.Tick, func() tea.Msg {
		ctx, cancel := context.WithTimeout(sh.ctx, 90*time.Second)
		defer cancel()
		v, err := sh.svc.Resolve(ctx, input)
		return resolvedMsg{input: input, video: v, err: err}
	})
}

func (h homeModel) Update(msg tea.Msg) (homeModel, tea.Cmd) {
	switch msg := msg.(type) {
	case spinner.TickMsg:
		if !h.loading {
			return h, nil
		}
		var cmd tea.Cmd
		h.spin, cmd = h.spin.Update(msg)
		return h, cmd

	case resolvedMsg:
		h.loading = false
		if msg.err != nil {
			h.err = msg.err
		}
		return h, nil

	case tea.MouseClickMsg:
		if h.loading {
			return h, nil
		}
		for i, v := range h.recent {
			if hit(msg, fmt.Sprintf("home:recent:%d", i)) {
				h.cursor = i
				return h.resolve(v.ID)
			}
		}
		if hit(msg, "home:go") {
			return h.resolve(h.input.Value())
		}
		if hit(msg, "home:input") {
			h.cursor = -1
			return h, h.input.Focus()
		}
		return h, nil

	case tea.PasteMsg:
		if h.loading {
			return h, nil
		}
		// Pasting a link is the main action: fetch immediately.
		h.cursor = -1
		h.input.SetValue(strings.TrimSpace(msg.Content))
		h.input.CursorEnd()
		return h.resolve(h.input.Value())

	case tea.KeyPressMsg:
		if h.loading {
			return h, nil
		}
		switch msg.String() {
		case "enter":
			if h.cursor >= 0 && h.cursor < len(h.recent) {
				return h.resolve(h.recent[h.cursor].ID)
			}
			return h.resolve(h.input.Value())
		case "down", "ctrl+n":
			if len(h.recent) > 0 {
				h.cursor = clamp(h.cursor+1, 0, len(h.recent)-1)
				h.input.Blur()
			}
			return h, nil
		case "up", "ctrl+p":
			if h.cursor >= 0 {
				h.cursor--
				if h.cursor < 0 {
					return h, h.input.Focus()
				}
			}
			return h, nil
		}
		if h.cursor >= 0 {
			// Typing while the list is focused jumps back to the input.
			h.cursor = -1
			cmd := h.input.Focus()
			var cmd2 tea.Cmd
			h.input, cmd2 = h.input.Update(msg)
			return h, tea.Batch(cmd, cmd2)
		}
		h.err = nil
	}

	var cmd tea.Cmd
	h.input, cmd = h.input.Update(msg)
	return h, cmd
}

func (h homeModel) View(width, height int) string {
	t := h.sh.theme
	boxW := clamp(width-8, 30, 72)
	h.input.SetWidth(boxW - 6)

	box := t.BoxFocused
	if h.cursor >= 0 {
		box = t.Box
	}
	inputBox := mark("home:input", box.Width(boxW).Render(h.input.View()))

	var status string
	switch {
	case h.loading:
		el := time.Since(h.started).Round(time.Second)
		status = h.spin.View() + t.Dim.Render(" Fetching video info…")
		if el >= 3*time.Second {
			status += t.Faded.Render(" " + el.String())
		}
	case h.err != nil:
		status = t.Err.Render("✗ " + truncate(errText(h.err), boxW-4))
		if hint := hintFor(h.err); hint != "" {
			status += "\n" + t.Faded.Render("  "+truncate(hint, boxW-4))
		}
	default:
		status = t.Faded.Render("youtube.com · youtu.be · shorts · music · bare IDs")
	}

	parts := []string{
		t.Logo(),
		"",
		t.Dim.Render("a tiny YouTube toolkit for your terminal"),
		"",
		"",
		inputBox,
		status,
	}

	if len(h.recent) > 0 {
		parts = append(parts, "", "", t.Section.Render("Recent"))
		for i, v := range h.recent {
			line := truncate(v.Title, boxW-14)
			meta := timecode.Format(v.Duration)
			row := lipgloss.NewStyle().Width(boxW - 8).Render(line)
			if i == h.cursor {
				parts = append(parts, mark(fmt.Sprintf("home:recent:%d", i), lipgloss.NewStyle().Foreground(t.Accent).Render("▸ "+row)+t.Dim.Render(meta)))
			} else {
				parts = append(parts, mark(fmt.Sprintf("home:recent:%d", i), t.Faded.Render("  ")+t.Text.Render(row)+t.Faded.Render(meta)))
			}
		}
	}

	help := []string{mark("home:go", "enter fetch"), "esc " + h.escAction, "ctrl+t theme"}
	if len(h.recent) > 0 {
		help = append(help, "↓ recent")
	}
	parts = append(parts, "", "", t.Faded.Render(strings.Join(help, "  ·  ")))

	// Left-align everything inside a centered column.
	col := lipgloss.NewStyle().Width(boxW).Render(lipgloss.JoinVertical(lipgloss.Left, centerLines(parts[:3], boxW)...) +
		"\n" + lipgloss.JoinVertical(lipgloss.Left, parts[3:]...))
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, col)
}

func centerLines(lines []string, w int) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = lipgloss.PlaceHorizontal(w, lipgloss.Center, l)
	}
	return out
}
