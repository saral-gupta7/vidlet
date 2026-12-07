package cli

import (
	"errors"
	"os"
	"os/exec"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/spf13/cobra"
)

func (a *app) doctorCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "Check that yt-dlp, ffmpeg and friends are installed",
		RunE: func(cmd *cobra.Command, _ []string) error {
			ok := true
			check := func(name, bin string, args []string, required bool, hint string) {
				path, err := exec.LookPath(bin)
				if err != nil {
					mark := th.Warning.Render("!")
					if required {
						mark, ok = th.Err.Render("✗"), false
					}
					lipgloss.Printf("%s %-10s %s\n", mark, name, th.Dim.Render("not found — "+hint))
					return
				}
				out, _ := exec.CommandContext(ctx(cmd), path, args...).CombinedOutput()
				ver := strings.TrimSpace(strings.SplitN(string(out), "\n", 2)[0])
				lipgloss.Printf("%s %-10s %s %s\n", th.OK.Render("✓"), name, ver, th.Faded.Render(path))
			}
			ffmpeg := a.cfg.FFmpeg
			if ffmpeg == "" {
				ffmpeg = "ffmpeg"
			}
			check("yt-dlp", a.cfg.YtDlp, []string{"--version"}, true, "brew install yt-dlp")
			check("ffmpeg", ffmpeg, []string{"-version"}, true, "brew install ffmpeg")
			check("deno", "deno", []string{"--version"}, false, "recommended JS runtime for YouTube (brew install deno)")

			dir := a.cfg.OutDir
			if err := os.MkdirAll(dir, 0o755); err != nil {
				ok = false
				lipgloss.Printf("%s %-10s %s\n", th.Err.Render("✗"), "output", err)
			} else {
				lipgloss.Printf("%s %-10s %s\n", th.OK.Render("✓"), "output", dir)
			}

			if !ok {
				return errors.New("some required tools are missing")
			}
			lipgloss.Println()
			lipgloss.Println(th.Dim.Render("Tip: if YouTube asks you to sign in, pass --cookies-from-browser chrome."))
			return nil
		},
	}
}
