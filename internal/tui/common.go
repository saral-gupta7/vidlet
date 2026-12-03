package tui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/saral-gupta7/vidlet/internal/core"
)

// Options configures the TUI.
type Options struct {
	OutDir  string
	Initial string // URL or ID to open immediately
	Version string
	Theme   string    // theme name (see Themes)
	Images  ImageMode // resolved image mode (kitty or blocks)
}

// shared is the state every screen and tab can read.
type shared struct {
	ctx    context.Context
	svc    *core.Service
	opts   Options
	theme  *Theme
	jobs   *jobList
	images *imageCache
}

// ---- messages -------------------------------------------------------------------

type toastKind int

const (
	toastInfo toastKind = iota
	toastSuccess
	toastError
)

type toastMsg struct {
	text string
	kind toastKind
}

type clearToastMsg struct{ id int }

func toast(kind toastKind, text string) tea.Cmd {
	return func() tea.Msg { return toastMsg{text: text, kind: kind} }
}

func toastErr(err error) tea.Cmd {
	return toast(toastError, errText(err))
}

type resolvedMsg struct {
	input string
	video *core.Video
	err   error
}

// ---- keys -------------------------------------------------------------------------

type globalKeys struct {
	Quit, Back, NextTab, PrevTab, Help key.Binding
	Tab1, Tab2, Tab3, Tab4             key.Binding
}

var keys = globalKeys{
	Quit:    key.NewBinding(key.WithKeys("q", "ctrl+c"), key.WithHelp("q", "quit")),
	Back:    key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "new video")),
	NextTab: key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "next tab")),
	PrevTab: key.NewBinding(key.WithKeys("shift+tab"), key.WithHelp("⇧tab", "prev tab")),
	Help:    key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "help")),
	Tab1:    key.NewBinding(key.WithKeys("1")),
	Tab2:    key.NewBinding(key.WithKeys("2")),
	Tab3:    key.NewBinding(key.WithKeys("3")),
	Tab4:    key.NewBinding(key.WithKeys("4")),
}

func bind(help, desc string, ks ...string) key.Binding {
	return key.NewBinding(key.WithKeys(ks...), key.WithHelp(help, desc))
}

// scrollKeys is a viewport keymap without letter shortcuts, so tabs can use
// letters for actions.
func scrollKeys() viewport.KeyMap {
	return viewport.KeyMap{
		PageDown:     bind("pgdn", "page down", "pgdown", "space"),
		PageUp:       bind("pgup", "page up", "pgup"),
		HalfPageDown: bind("ctrl+d", "half page down", "ctrl+d"),
		HalfPageUp:   bind("ctrl+u", "half page up", "ctrl+u"),
		Down:         bind("↓/j", "down", "down", "j"),
		Up:           bind("↑/k", "up", "up", "k"),
		Left:         key.NewBinding(key.WithDisabled()),
		Right:        key.NewBinding(key.WithDisabled()),
	}
}

// ---- helpers ------------------------------------------------------------------------

func errText(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	if len(msg) > 0 {
		msg = strings.ToUpper(msg[:1]) + msg[1:]
	}
	return msg
}

// prettyPath shortens the home directory to ~.
func prettyPath(p string) string {
	if home, err := os.UserHomeDir(); err == nil && strings.HasPrefix(p, home) {
		return "~" + strings.TrimPrefix(p, home)
	}
	return p
}

// truncate shortens s (which may contain ANSI styling) to w cells.
func truncate(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= w {
		return s
	}
	return ansi.Truncate(s, w, "…")
}

func baseName(p string) string { return filepath.Base(p) }

func after(d time.Duration, msg tea.Msg) tea.Cmd {
	return tea.Tick(d, func(time.Time) tea.Msg { return msg })
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
