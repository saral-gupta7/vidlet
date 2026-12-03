package tui

import (
	"image/color"
	"sort"
	"strings"

	"charm.land/lipgloss/v2"
)

// Palette is the raw color set of a theme for one background (dark or light).
type Palette struct {
	Accent, Accent2, Accent3 string // primary, gradient end, section headings
	Fg, Muted, Faint, Border string
	Success, Error, Warn     string
	Selected                 string // background of selected rows
}

// ThemeDef is a named theme with dark- and light-background palettes.
type ThemeDef struct {
	Name        string
	Description string
	Dark, Light Palette
}

// Neutral bases shared by most themes.
var (
	neutralDark  = Palette{Fg: "#ECECF1", Muted: "#9A9AA5", Faint: "#5C5C66", Border: "#34343E", Success: "#4ADE80", Error: "#F87171", Warn: "#FBBF24", Selected: "#1E1E26"}
	neutralLight = Palette{Fg: "#1E1E24", Muted: "#6B6B76", Faint: "#A8A8B3", Border: "#D9D9E0", Success: "#16A34A", Error: "#DC2626", Warn: "#B45309", Selected: "#EEEEF3"}
)

func withAccents(base Palette, a, a2, a3 string) Palette {
	base.Accent, base.Accent2, base.Accent3 = a, a2, a3
	return base
}

// Themes is the theme registry. "ember" is the default.
var Themes = map[string]ThemeDef{
	"ember": {Name: "ember", Description: "coral → amber, the vidlet default",
		Dark:  withAccents(neutralDark, "#FF4D6D", "#FF9F45", "#A78BFA"),
		Light: withAccents(neutralLight, "#E8325A", "#E8701A", "#6D4AE0")},
	"tokyo-night": {Name: "tokyo-night", Description: "neon blues of a Tokyo night",
		Dark: Palette{Accent: "#7AA2F7", Accent2: "#BB9AF7", Accent3: "#7DCFFF", Fg: "#C0CAF5", Muted: "#828BB8", Faint: "#565F89",
			Border: "#2F334D", Success: "#9ECE6A", Error: "#F7768E", Warn: "#E0AF68", Selected: "#1F2335"},
		Light: Palette{Accent: "#2E7DE9", Accent2: "#9854F1", Accent3: "#007197", Fg: "#3760BF", Muted: "#6172B0", Faint: "#A1A6C5",
			Border: "#C4C8DA", Success: "#587539", Error: "#F52A65", Warn: "#8C6C3E", Selected: "#E1E2E7"}},
	"catppuccin": {Name: "catppuccin", Description: "soothing pastel mocha / latte",
		Dark: Palette{Accent: "#CBA6F7", Accent2: "#F5C2E7", Accent3: "#89B4FA", Fg: "#CDD6F4", Muted: "#A6ADC8", Faint: "#6C7086",
			Border: "#313244", Success: "#A6E3A1", Error: "#F38BA8", Warn: "#F9E2AF", Selected: "#1E1E2E"},
		Light: Palette{Accent: "#8839EF", Accent2: "#EA76CB", Accent3: "#1E66F5", Fg: "#4C4F69", Muted: "#6C6F85", Faint: "#9CA0B0",
			Border: "#CCD0DA", Success: "#40A02B", Error: "#D20F39", Warn: "#DF8E1D", Selected: "#E6E9EF"}},
	"rose-pine": {Name: "rose-pine", Description: "all natural pine, faux fur and a bit of soho vibes",
		Dark: Palette{Accent: "#EBBCBA", Accent2: "#C4A7E7", Accent3: "#9CCFD8", Fg: "#E0DEF4", Muted: "#908CAA", Faint: "#6E6A86",
			Border: "#26233A", Success: "#9CCFD8", Error: "#EB6F92", Warn: "#F6C177", Selected: "#1F1D2E"},
		Light: Palette{Accent: "#D7827E", Accent2: "#907AA9", Accent3: "#56949F", Fg: "#575279", Muted: "#797593", Faint: "#9893A5",
			Border: "#DFDAD9", Success: "#56949F", Error: "#B4637A", Warn: "#EA9D34", Selected: "#F2E9E1"}},
	"gruvbox": {Name: "gruvbox", Description: "retro groove, warm and earthy",
		Dark: Palette{Accent: "#FE8019", Accent2: "#FABD2F", Accent3: "#83A598", Fg: "#EBDBB2", Muted: "#A89984", Faint: "#665C54",
			Border: "#3C3836", Success: "#B8BB26", Error: "#FB4934", Warn: "#FABD2F", Selected: "#32302F"},
		Light: Palette{Accent: "#AF3A03", Accent2: "#B57614", Accent3: "#076678", Fg: "#3C3836", Muted: "#7C6F64", Faint: "#A89984",
			Border: "#D5C4A1", Success: "#79740E", Error: "#9D0006", Warn: "#B57614", Selected: "#EBDBB2"}},
	"nord": {Name: "nord", Description: "arctic, north-bluish calm",
		Dark: Palette{Accent: "#88C0D0", Accent2: "#81A1C1", Accent3: "#B48EAD", Fg: "#ECEFF4", Muted: "#D8DEE9", Faint: "#616E88",
			Border: "#3B4252", Success: "#A3BE8C", Error: "#BF616A", Warn: "#EBCB8B", Selected: "#2E3440"},
		Light: Palette{Accent: "#5E81AC", Accent2: "#81A1C1", Accent3: "#B48EAD", Fg: "#2E3440", Muted: "#4C566A", Faint: "#9AA5B8",
			Border: "#D8DEE9", Success: "#5F8A4A", Error: "#BF616A", Warn: "#C08B30", Selected: "#E5E9F0"}},
	"dracula": {Name: "dracula", Description: "the classic dark vampire palette",
		Dark: Palette{Accent: "#FF79C6", Accent2: "#BD93F9", Accent3: "#8BE9FD", Fg: "#F8F8F2", Muted: "#BFBFD0", Faint: "#6272A4",
			Border: "#44475A", Success: "#50FA7B", Error: "#FF5555", Warn: "#F1FA8C", Selected: "#2B2D3A"},
		Light: Palette{Accent: "#C2408C", Accent2: "#7C4DCC", Accent3: "#1F8FA8", Fg: "#282A36", Muted: "#5A5D72", Faint: "#A0A3B8",
			Border: "#D6D7E0", Success: "#2E8B47", Error: "#D32F2F", Warn: "#9A7B00", Selected: "#ECECF3"}},
	"matrix": {Name: "matrix", Description: "green phosphor on black",
		Dark:  withAccents(Palette{Fg: "#C8FACC", Muted: "#6FBF73", Faint: "#2F6B33", Border: "#1C3A1E", Success: "#5CFF6B", Error: "#FF5F5F", Warn: "#E6FF5C", Selected: "#0F2411"}, "#39FF14", "#B6FF3B", "#00E5A0"),
		Light: withAccents(Palette{Fg: "#0B3D12", Muted: "#2E7D32", Faint: "#8DBF90", Border: "#C8E6C9", Success: "#1B5E20", Error: "#C62828", Warn: "#827717", Selected: "#E8F5E9"}, "#1B8A2E", "#4E9A06", "#00796B")},
	"mono": {Name: "mono", Description: "no color, just contrast",
		Dark:  withAccents(Palette{Fg: "#EDEDED", Muted: "#A0A0A0", Faint: "#5E5E5E", Border: "#333333", Success: "#EDEDED", Error: "#FFFFFF", Warn: "#CFCFCF", Selected: "#222222"}, "#FFFFFF", "#9E9E9E", "#D6D6D6"),
		Light: withAccents(Palette{Fg: "#111111", Muted: "#555555", Faint: "#A5A5A5", Border: "#DADADA", Success: "#111111", Error: "#000000", Warn: "#333333", Selected: "#EFEFEF"}, "#000000", "#6B6B6B", "#2A2A2A")},
}

// DefaultTheme is used when nothing is configured.
const DefaultTheme = "ember"

// ThemeNames returns theme names, default first then alphabetical.
func ThemeNames() []string {
	names := make([]string, 0, len(Themes))
	for n := range Themes {
		if n != DefaultTheme {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	return append([]string{DefaultTheme}, names...)
}

// LookupTheme finds a theme by (case-insensitive) name.
func LookupTheme(name string) (ThemeDef, bool) {
	d, ok := Themes[strings.ToLower(strings.TrimSpace(name))]
	return d, ok
}

// Theme holds every color and style used by the UI. It is rebuilt when the
// theme changes or the terminal reports its background color.
type Theme struct {
	Name   string
	IsDark bool

	Accent, Accent2, Accent3       color.Color
	Fg, Muted, Faint, Border       color.Color
	Success, Error, Warn, Selected color.Color

	Title, Subtitle, Text, Dim, Faded lipgloss.Style
	Label, Value, Key, KeyDesc        lipgloss.Style
	TabActive, TabInactive            lipgloss.Style
	Badge, Pill, PillActive           lipgloss.Style
	OK, Err, Warning                  lipgloss.Style
	Box, BoxFocused                   lipgloss.Style
	Section                           lipgloss.Style
	Highlight, HighlightSelected      lipgloss.Style
	Button, ButtonPrimary             lipgloss.Style
	Chip, ChipActive                  lipgloss.Style
	RowSelected                       lipgloss.Style
}

// NewTheme builds a theme. Unknown names fall back to the default.
func NewTheme(name string, isDark bool) Theme {
	def, ok := LookupTheme(name)
	if !ok {
		def = Themes[DefaultTheme]
	}
	p := def.Light
	if isDark {
		p = def.Dark
	}
	c := lipgloss.Color
	t := Theme{
		Name: def.Name, IsDark: isDark,
		Accent: c(p.Accent), Accent2: c(p.Accent2), Accent3: c(p.Accent3),
		Fg: c(p.Fg), Muted: c(p.Muted), Faint: c(p.Faint), Border: c(p.Border),
		Success: c(p.Success), Error: c(p.Error), Warn: c(p.Warn), Selected: c(p.Selected),
	}
	onAccent := lipgloss.Color("#FFFFFF")
	if isDark && isLight(p.Accent) {
		onAccent = lipgloss.Color("#111111")
	}

	s := lipgloss.NewStyle
	t.Title = s().Foreground(t.Fg).Bold(true)
	t.Subtitle = s().Foreground(t.Muted)
	t.Text = s().Foreground(t.Fg)
	t.Dim = s().Foreground(t.Muted)
	t.Faded = s().Foreground(t.Faint)
	t.Label = s().Foreground(t.Muted).Width(12)
	t.Value = s().Foreground(t.Fg)
	t.Key = s().Foreground(t.Fg).Bold(true)
	t.KeyDesc = s().Foreground(t.Muted)
	t.TabActive = s().Foreground(t.Accent).Bold(true).Padding(0, 1)
	t.TabInactive = s().Foreground(t.Muted).Padding(0, 1)
	t.Badge = s().Foreground(onAccent).Background(t.Accent).Bold(true).Padding(0, 1)
	t.Pill = s().Foreground(t.Muted).Padding(0, 1)
	t.PillActive = s().Foreground(t.Accent).Bold(true).Padding(0, 1)
	t.OK = s().Foreground(t.Success)
	t.Err = s().Foreground(t.Error)
	t.Warning = s().Foreground(t.Warn)
	t.Box = s().Border(lipgloss.RoundedBorder()).BorderForeground(t.Border).Padding(0, 1)
	t.BoxFocused = t.Box.BorderForeground(t.Accent)
	t.Section = s().Foreground(t.Accent3).Bold(true)
	t.Highlight = s().Foreground(lipgloss.Color("#000000")).Background(t.Warn)
	t.HighlightSelected = s().Foreground(onAccent).Background(t.Accent).Bold(true)
	t.Button = s().Foreground(t.Fg).Background(t.Selected).Padding(0, 1)
	t.ButtonPrimary = s().Foreground(onAccent).Background(t.Accent).Bold(true).Padding(0, 1)
	t.Chip = s().Foreground(t.Faint)
	t.ChipActive = s().Foreground(t.Accent).Bold(true)
	t.RowSelected = s().Background(t.Selected)
	return t
}

// isLight reports whether a hex color is bright (needs dark text on top).
func isLight(hex string) bool {
	h := strings.TrimPrefix(hex, "#")
	if len(h) != 6 {
		return false
	}
	var r, g, b int
	for i, p := range []*int{&r, &g, &b} {
		v := 0
		for _, ch := range h[i*2 : i*2+2] {
			v *= 16
			switch {
			case ch >= '0' && ch <= '9':
				v += int(ch - '0')
			case ch >= 'a' && ch <= 'f':
				v += int(ch-'a') + 10
			case ch >= 'A' && ch <= 'F':
				v += int(ch-'A') + 10
			}
		}
		*p = v
	}
	return (299*r+587*g+114*b)/1000 > 150
}

// Gradient colors each rune of s along the accent gradient.
func (t Theme) Gradient(s string, bold bool) string {
	runes := []rune(s)
	if len(runes) == 0 {
		return ""
	}
	colors := lipgloss.Blend1D(len(runes), t.Accent, t.Accent2)
	var b strings.Builder
	for i, r := range runes {
		b.WriteString(lipgloss.NewStyle().Foreground(colors[i]).Bold(bold).Render(string(r)))
	}
	return b.String()
}

// Swatch renders a small preview of the theme's colors.
func (t Theme) Swatch() string {
	var b strings.Builder
	for _, c := range []color.Color{t.Accent, t.Accent2, t.Accent3, t.Success, t.Warn, t.Error} {
		b.WriteString(lipgloss.NewStyle().Foreground(c).Render("●"))
	}
	return b.String()
}
