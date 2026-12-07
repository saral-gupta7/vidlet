package tui

import (
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
)

func (t *infoTab) View(w, h int) string {
	th := t.sh.theme
	if len(t.fields) == 0 {
		return th.Dim.Render("No metadata.")
	}
	lw, lh := t.listSize()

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
