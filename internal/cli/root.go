// Package cli defines vidlet's commands. With no subcommand it launches the
// interactive TUI; subcommands expose every feature for scripting.
package cli

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/saral-gupta7/vidlet/internal/config"
	"github.com/saral-gupta7/vidlet/internal/core"
	"github.com/saral-gupta7/vidlet/internal/tui"
	"github.com/saral-gupta7/vidlet/internal/ytdlp"
)

type app struct {
	cfg     config.Config
	version string
}

func (a *app) service() *core.Service {
	return core.NewService(&ytdlp.Client{
		Bin:                a.cfg.YtDlp,
		FFmpeg:             a.cfg.FFmpeg,
		CookiesFromBrowser: a.cfg.CookiesFromBrowser,
		CookiesFile:        a.cfg.CookiesFile,
		ExtraArgs:          a.cfg.YtDlpArgs,
	})
}

// NewRoot builds the command tree.
func NewRoot(version string) *cobra.Command {
	a := &app{cfg: config.Defaults(), version: version}

	root := &cobra.Command{
		Use:   "vidlet [url]",
		Short: "A fast, minimal YouTube toolkit for your terminal",
		Long: "vidlet grabs metadata, thumbnails, transcripts and clips from YouTube.\n\n" +
			"Run it with no arguments for the interactive UI, or pass a URL to open it directly.",
		Example: `  vidlet
  vidlet https://youtu.be/jNQXAC9IVRw
  vidlet transcript dQw4w9WgXcQ --format srt > subs.srt
  vidlet clip https://youtu.be/jNQXAC9IVRw --from 0:03 --to 0:08`,
		Args:          cobra.MaximumNArgs(1),
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			a.cfg.OutDir = config.ExpandHome(a.cfg.OutDir)
			if a.cfg.Theme == "" {
				a.cfg.Theme = tui.DefaultTheme
			}
			if _, ok := tui.LookupTheme(a.cfg.Theme); !ok {
				return fmt.Errorf("unknown theme %q — available: %s", a.cfg.Theme, strings.Join(tui.ThemeNames(), ", "))
			}
			th = tui.NewTheme(a.cfg.Theme, true)
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := requireTTY(); err != nil {
				return err
			}
			opts := tui.Options{
				OutDir: a.cfg.OutDir, Version: version, Theme: a.cfg.Theme,
				Images: tui.ResolveImageMode(a.cfg.Images),
			}
			if len(args) == 1 {
				opts.Initial = args[0]
			}
			return tui.Run(cmd.Context(), a.service(), opts)
		},
	}

	f := root.PersistentFlags()
	f.StringVarP(&a.cfg.OutDir, "output", "o", a.cfg.OutDir, "folder for downloads and saved files ($"+config.EnvOutDir+")")
	f.StringVar(&a.cfg.CookiesFromBrowser, "cookies-from-browser", a.cfg.CookiesFromBrowser, "use cookies from a browser, e.g. chrome, firefox, safari ($"+config.EnvCookieBr+")")
	f.StringVar(&a.cfg.CookiesFile, "cookies", a.cfg.CookiesFile, "Netscape cookies.txt file ($"+config.EnvCookies+")")
	f.StringVar(&a.cfg.YtDlp, "yt-dlp", a.cfg.YtDlp, "path to yt-dlp ($"+config.EnvYtDlp+")")
	f.StringVar(&a.cfg.FFmpeg, "ffmpeg", a.cfg.FFmpeg, "path to ffmpeg ($"+config.EnvFFmpeg+")")
	f.StringVar(&a.cfg.Theme, "theme", a.cfg.Theme, "color theme: "+strings.Join(tui.ThemeNames(), ", ")+" ($"+config.EnvTheme+")")
	f.StringVar(&a.cfg.Images, "images", a.cfg.Images, "thumbnail previews: auto, kitty or blocks ($"+config.EnvImages+")")

	root.AddCommand(
		a.infoCmd(),
		a.thumbCmd(),
		a.transcriptCmd(),
		a.clipCmd(),
		a.doctorCmd(),
		a.themesCmd(),
	)
	return root
}

func requireTTY() error {
	if st, err := os.Stdout.Stat(); err == nil && st.Mode()&os.ModeCharDevice == 0 {
		return fmt.Errorf("the interactive UI needs a terminal; use a subcommand (vidlet --help) for scripting")
	}
	return nil
}

// ctx returns the command's context (cancelled on ^C by fang).
func ctx(cmd *cobra.Command) context.Context {
	if c := cmd.Context(); c != nil {
		return c
	}
	return context.Background()
}
