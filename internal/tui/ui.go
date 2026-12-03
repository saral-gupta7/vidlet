package tui

import (
	"os/exec"
	"runtime"
	"strings"

	tea "charm.land/bubbletea/v2"
	zone "github.com/lrstanley/bubblezone/v2"
)

// ---- mouse zones -------------------------------------------------------------------
//
// Clickable regions are wrapped with bubblezone markers while rendering; the
// root view strips them with zone.Scan and remembers their screen positions.

var zonesOn bool

func enableZones() {
	if !zonesOn {
		zone.NewGlobal()
		zonesOn = true
	}
}

// mark makes s clickable under id.
func mark(id, s string) string {
	if !zonesOn {
		return s
	}
	return zone.Mark(id, s)
}

func scanZones(s string) string {
	if !zonesOn {
		return s
	}
	return zone.Scan(s)
}

// isClick reports whether msg is a left click.
func isClick(msg tea.Msg) (tea.MouseClickMsg, bool) {
	c, ok := msg.(tea.MouseClickMsg)
	return c, ok && c.Button == tea.MouseLeft
}

// hit reports whether the mouse event happened inside zone id.
func hit(msg tea.MouseMsg, id string) bool {
	if !zonesOn {
		return false
	}
	z := zone.Get(id)
	return z != nil && z.InBounds(msg)
}

// hitPrefix returns the suffix of the first zone "prefix+suffix" (for suffix
// in candidates) that contains the mouse event.
func hitAny(msg tea.MouseMsg, ids ...string) (string, bool) {
	for _, id := range ids {
		if hit(msg, id) {
			return id, true
		}
	}
	return "", false
}

// ---- buttons ---------------------------------------------------------------------

// button renders a clickable pill. Primary buttons use the accent color.
func button(th *Theme, id, label string, primary bool) string {
	st := th.Button
	if primary {
		st = th.ButtonPrimary
	}
	return mark(id, st.Render(label))
}

// buttonRow joins buttons with a gap.
func buttonRow(btns ...string) string { return strings.Join(btns, " ") }

// ---- clipboard -------------------------------------------------------------------

type copiedMsg struct {
	key  string
	what string
}

// copyText puts s on the system clipboard. It prefers the OS tool (pbcopy,
// wl-copy, xclip, clip.exe) and falls back to OSC 52, which works over SSH
// and in most modern terminals.
func copyText(key, what, s string) tea.Cmd {
	return func() tea.Msg {
		if err := nativeCopy(s); err != nil {
			return tea.BatchMsg{tea.SetClipboard(s), func() tea.Msg { return copiedMsg{key: key, what: what} }}
		}
		return copiedMsg{key: key, what: what}
	}
}

func nativeCopy(s string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("pbcopy")
	case "windows":
		cmd = exec.Command("clip.exe")
	default:
		switch {
		case has("wl-copy"):
			cmd = exec.Command("wl-copy")
		case has("xclip"):
			cmd = exec.Command("xclip", "-selection", "clipboard")
		case has("xsel"):
			cmd = exec.Command("xsel", "--clipboard", "--input")
		default:
			return exec.ErrNotFound
		}
	}
	cmd.Stdin = strings.NewReader(s)
	return cmd.Run()
}

func has(bin string) bool {
	_, err := exec.LookPath(bin)
	return err == nil
}
