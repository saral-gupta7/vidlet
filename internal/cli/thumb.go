package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/saral-gupta7/vidlet/internal/core"
)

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
