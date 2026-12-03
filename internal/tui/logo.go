package tui

import (
	"strings"

	"charm.land/lipgloss/v2"
)

// 3×5 pixel glyphs for the wordmark. Rendered with half blocks, so two pixel
// rows share one terminal row, and each pixel is two columns wide.
var glyphs = map[rune][5]string{
	'v': {"x.x", "x.x", "x.x", "x.x", ".x."},
	'i': {"xxx", ".x.", ".x.", ".x.", "xxx"},
	'd': {"xx.", "x.x", "x.x", "x.x", "xx."},
	'l': {"x..", "x..", "x..", "x..", "xxx"},
	'e': {"xxx", "x..", "xx.", "x..", "xxx"},
	't': {"xxx", ".x.", ".x.", ".x.", ".x."},
}

// Logo renders the gradient "vidlet" wordmark.
func (t Theme) Logo() string {
	const word = "vidlet"
	const rows = 6 // 5 pixel rows padded to an even count
	var grid [rows][]bool
	for i, r := range word {
		g := glyphs[r]
		for y := 0; y < rows; y++ {
			if i > 0 {
				grid[y] = append(grid[y], false, false) // letter spacing
			}
			for x := 0; x < 3; x++ {
				on := y < 5 && g[y][x] == 'x'
				grid[y] = append(grid[y], on, on)
			}
		}
	}
	width := len(grid[0])
	colors := lipgloss.Blend1D(width, t.Accent, t.Accent2)
	var b strings.Builder
	for y := 0; y < rows; y += 2 {
		for x := 0; x < width; x++ {
			top, bot := grid[y][x], grid[y+1][x]
			ch := " "
			switch {
			case top && bot:
				ch = "█"
			case top:
				ch = "▀"
			case bot:
				ch = "▄"
			}
			b.WriteString(lipgloss.NewStyle().Foreground(colors[x]).Render(ch))
		}
		if y+2 < rows {
			b.WriteByte('\n')
		}
	}
	return b.String()
}
