package cli

import (
	"fmt"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/saral-gupta7/vidlet/internal/core"
	"github.com/saral-gupta7/vidlet/internal/timecode"
	"github.com/saral-gupta7/vidlet/internal/tui"
)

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
