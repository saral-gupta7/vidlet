package cli

import (
	"fmt"
	"os"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/spf13/cobra"

	"github.com/saral-gupta7/vidlet/internal/core"
	"github.com/saral-gupta7/vidlet/internal/timecode"
)

func (a *app) infoCmd() *cobra.Command {
	var asJSON, save bool
	cmd := &cobra.Command{
		Use:   "info <url>",
		Short: "Show video metadata",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			svc := a.service()
			v, err := svc.Resolve(ctx(cmd), args[0])
			if err != nil {
				return err
			}
			if save {
				p, err := svc.SaveMetadata(v, a.cfg.OutDir)
				if err != nil {
					return err
				}
				success("saved %s", p)
				return nil
			}
			if asJSON {
				_, err := os.Stdout.Write(v.Raw)
				fmt.Println()
				return err
			}
			lipgloss.Println(infoCard(v))
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print yt-dlp's full JSON")
	cmd.Flags().BoolVar(&save, "save", false, "save the full JSON to the output folder")
	return cmd
}

func infoCard(v *core.Video) string {
	num := func(p *int64) string {
		if p == nil {
			return "—"
		}
		return core.Grouped(*p)
	}
	row := func(k, val string) string { return th.Label.Render(k) + th.Value.Render(val) }
	rows := []string{
		th.Title.Render(v.Title),
		th.Dim.Render(v.URL),
		"",
		row("Channel", v.Channel),
		row("Duration", timecode.Format(v.Duration)),
		row("Views", num(v.Views)),
		row("Likes", num(v.Likes)),
	}
	if !v.Uploaded.IsZero() {
		rows = append(rows, row("Uploaded", v.Uploaded.Format("2 Jan 2006")))
	}
	if len(v.Heights) > 0 {
		rows = append(rows, row("Max quality", fmt.Sprintf("%dp", v.Heights[0])))
	}
	if len(v.Captions) > 0 {
		var c []string
		for _, t := range v.Captions {
			c = append(c, t.Lang+map[bool]string{true: " (auto)", false: ""}[t.Auto])
		}
		rows = append(rows, row("Captions", strings.Join(c, ", ")))
	}
	if len(v.Chapters) > 0 {
		rows = append(rows, "", th.Section.Render("Chapters"))
		for _, c := range v.Chapters {
			rows = append(rows, lipgloss.NewStyle().Foreground(th.Accent).Width(10).Render(timecode.Format(c.Start))+c.Title)
		}
	}
	return th.Box.Render(strings.Join(rows, "\n"))
}
