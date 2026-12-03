package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/spf13/cobra"

	"github.com/saral-gupta7/vidlet/internal/config"
	"github.com/saral-gupta7/vidlet/internal/core"
	"github.com/saral-gupta7/vidlet/internal/timecode"
	"github.com/saral-gupta7/vidlet/internal/transcript"
	"github.com/saral-gupta7/vidlet/internal/tui"
)

var (
	th      = tui.NewTheme(tui.DefaultTheme, true) // replaced in PersistentPreRun
	stderrW = io.Writer(os.Stderr)
)

func status(format string, a ...any) {
	lipgloss.Fprintln(stderrW, th.Dim.Render(fmt.Sprintf(format, a...)))
}

func success(format string, a ...any) {
	lipgloss.Fprintln(stderrW, th.OK.Render("✓ ")+fmt.Sprintf(format, a...))
}

// ---- info -------------------------------------------------------------------------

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

// ---- thumbnail --------------------------------------------------------------------

func (a *app) thumbCmd() *cobra.Command {
	var size string
	cmd := &cobra.Command{
		Use:     "thumb <url>",
		Aliases: []string{"thumbnail"},
		Short:   "Download the thumbnail",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			tv, ok := core.FindThumbnailVariant(size)
			if !ok {
				return fmt.Errorf("unknown size %q (want maxres, sd, hq or mq)", size)
			}
			svc := a.service()
			v, err := svc.Resolve(ctx(cmd), args[0])
			if err != nil {
				return err
			}
			path, got, err := svc.SaveThumbnail(ctx(cmd), v, tv, a.cfg.OutDir, true)
			if err != nil {
				return err
			}
			if got.Key != tv.Key {
				status("%s not available, saved %s instead", tv.Label, got.Label)
			}
			success("saved %s", path)
			fmt.Println(path)
			return nil
		},
	}
	cmd.Flags().StringVarP(&size, "size", "s", "maxres", "maxres | sd | hq | mq")
	return cmd
}

// ---- transcript -------------------------------------------------------------------

func (a *app) transcriptCmd() *cobra.Command {
	var lang, format, out string
	var auto, timestamps, list bool
	cmd := &cobra.Command{
		Use:     "transcript <url>",
		Aliases: []string{"subs", "captions"},
		Short:   "Print or save the transcript",
		Long:    "Prints the transcript to stdout, or writes it to a file with --out (use --out . to save into the output folder).",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			f, err := transcript.ParseFormat(format)
			if err != nil {
				return err
			}
			svc := a.service()
			v, err := svc.Resolve(ctx(cmd), args[0])
			if err != nil {
				return err
			}
			if len(v.Captions) == 0 {
				return errors.New("this video has no captions")
			}
			if list {
				for _, t := range v.Captions {
					fmt.Printf("%-10s %s\n", t.Lang, t.Label())
				}
				return nil
			}
			idx := v.DefaultCaption()
			if lang != "" {
				if idx = v.FindCaption(lang, auto); idx < 0 {
					return fmt.Errorf("no %q captions (try --list)", lang)
				}
			}
			track := v.Captions[idx]
			tr, err := svc.Transcript(ctx(cmd), v, track)
			if err != nil {
				return err
			}
			text, err := tr.Render(f, timestamps)
			if err != nil {
				return err
			}
			switch out {
			case "", "-":
				_, err = io.WriteString(os.Stdout, text)
				return err
			case ".":
				out = filepath.Join(a.cfg.OutDir, fmt.Sprintf("%s [%s].%s.%s", core.SafeName(v.Title), v.ID, tr.Lang, f))
			}
			if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(out, []byte(text), 0o644); err != nil {
				return err
			}
			success("saved %s (%s, %s words)", out, track.Label(), core.Grouped(int64(tr.WordCount())))
			return nil
		},
	}
	fl := cmd.Flags()
	fl.StringVarP(&lang, "lang", "l", "", "caption language, e.g. en (default: best match)")
	fl.BoolVar(&auto, "auto", false, "prefer auto-generated captions for --lang")
	fl.StringVarP(&format, "format", "f", "txt", "txt | srt | vtt | json")
	fl.BoolVarP(&timestamps, "timestamps", "t", false, "prefix lines with timestamps (txt)")
	fl.StringVar(&out, "out", "", "write to a file instead of stdout ('.' = output folder)")
	fl.BoolVar(&list, "list", false, "list available caption tracks")
	return cmd
}

// ---- clip / download -----------------------------------------------------------------

func (a *app) clipCmd() *cobra.Command {
	var from, to, format string
	var quality int
	var precise bool
	cmd := &cobra.Command{
		Use:     "clip <url>",
		Aliases: []string{"download", "dl"},
		Short:   "Download a clip (or the whole video) as MP4/MP3/M4A",
		Example: `  vidlet clip URL --from 1:20 --to 1:45
  vidlet clip URL --from 90 --to 2m --precise
  vidlet dl URL --format mp3          # whole video as audio
  vidlet dl URL --quality 720`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			kind, err := core.ParseMediaKind(format)
			if err != nil {
				return err
			}
			var start, end float64
			if from != "" {
				if start, err = timecode.Parse(from); err != nil {
					return fmt.Errorf("--from: %w", err)
				}
			}
			if to != "" {
				if end, err = timecode.Parse(to); err != nil {
					return fmt.Errorf("--to: %w", err)
				}
			}
			svc := a.service()
			v, err := svc.Resolve(ctx(cmd), args[0])
			if err != nil {
				return err
			}
			req := core.DownloadRequest{Video: v, Kind: kind, MaxHeight: quality, Start: start, End: end, Precise: precise, OutDir: a.cfg.OutDir}
			if err := req.Validate(); err != nil {
				return err
			}
			started := time.Now()
			path, err := tui.RunDownload(ctx(cmd), svc, req, a.cfg.Theme)
			if err != nil {
				return err
			}
			var size string
			if st, err := os.Stat(path); err == nil {
				size = core.HumanBytes(st.Size())
			}
			success("%s  %s", path, th.Faded.Render(size+" · "+time.Since(started).Round(100*time.Millisecond).String()))
			return nil
		},
	}
	fl := cmd.Flags()
	fl.StringVar(&from, "from", "", "start time, e.g. 1:20, 90, 1m30s")
	fl.StringVar(&to, "to", "", "end time (default: end of video)")
	fl.StringVarP(&format, "format", "f", "mp4", "mp4 | mp3 | m4a")
	fl.IntVarP(&quality, "quality", "q", 1080, "max video height, 0 = best available")
	fl.BoolVar(&precise, "precise", false, "frame-accurate cuts (re-encodes the edges)")
	return cmd
}

// ---- doctor -------------------------------------------------------------------------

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

// ---- themes -------------------------------------------------------------------------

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
