package cli

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/spf13/cobra"

	"github.com/saral-gupta7/vidlet/internal/config"
	"github.com/saral-gupta7/vidlet/internal/tui"
)

func (a *app) themesCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "themes [name]",
		Short: "List themes, or set the default theme",
		Example: `  vidlet themes
  vidlet themes tokyo-night`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 1 {
				def, ok := tui.LookupTheme(args[0])
				if !ok {
					return fmt.Errorf("unknown theme %q (run `vidlet themes`)", args[0])
				}
				if err := config.SaveSettings(func(s *config.Settings) { s.Theme = def.Name }); err != nil {
					return err
				}
				success("theme set to %s", def.Name)
				return nil
			}
			for _, n := range tui.ThemeNames() {
				t := tui.NewTheme(n, true)
				marker := "  "
				if n == a.cfg.Theme || (a.cfg.Theme == "" && n == tui.DefaultTheme) {
					marker = t.OK.Render("● ")
				}
				lipgloss.Printf("%s%s  %-13s %s\n", marker, t.Swatch(), t.Gradient(n, true)+strings.Repeat(" ", max(0, 13-len(n))), t.Dim.Render(tui.Themes[n].Description))
			}
			lipgloss.Println(th.Faded.Render("\nSet one with `vidlet themes <name>`, --theme, $VIDLET_THEME, or ctrl+t in the app."))
			return nil
		},
	}
}
