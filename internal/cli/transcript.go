package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/saral-gupta7/vidlet/internal/core"
	"github.com/saral-gupta7/vidlet/internal/transcript"
)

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
