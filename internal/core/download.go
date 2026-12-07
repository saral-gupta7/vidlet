package core

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/saral-gupta7/vidlet/internal/timecode"
	"github.com/saral-gupta7/vidlet/internal/youtube"
	"github.com/saral-gupta7/vidlet/internal/ytdlp"
)

type MediaKind string

const (
	MediaVideo MediaKind = "mp4"
	MediaMP3   MediaKind = "mp3"
	MediaM4A   MediaKind = "m4a"
)

var MediaKinds = []MediaKind{MediaVideo, MediaMP3, MediaM4A}

func (k MediaKind) Label() string {
	switch k {
	case MediaMP3:
		return "MP3 audio"
	case MediaM4A:
		return "M4A audio"
	}
	return "MP4 video"
}

func (k MediaKind) IsAudio() bool { return k != MediaVideo }

func ParseMediaKind(s string) (MediaKind, error) {
	for _, k := range MediaKinds {
		if strings.EqualFold(s, string(k)) {
			return k, nil
		}
	}
	switch strings.ToLower(s) {
	case "video":
		return MediaVideo, nil
	case "audio":
		return MediaMP3, nil
	}
	return "", fmt.Errorf("unknown format %q (want mp4, mp3 or m4a)", s)
}

type DownloadRequest struct {
	Video     *Video
	Kind      MediaKind
	MaxHeight int     // 0 = best available
	Start     float64 // seconds
	End       float64 // seconds; 0 = until the end
	Precise   bool    // re-encode around cuts for frame accuracy
	OutDir    string
}

func (r DownloadRequest) IsClip() bool {
	return r.Start > 0 || (r.End > 0 && (r.Video.Duration == 0 || r.End < r.Video.Duration))
}

func (r DownloadRequest) Validate() error {
	if r.Video == nil {
		return errors.New("no video")
	}
	if r.Video.IsLive() {
		return errors.New("live streams can't be downloaded until they end")
	}
	if r.Start < 0 || r.End < 0 {
		return errors.New("times can't be negative")
	}
	if r.End > 0 && r.End <= r.Start {
		return errors.New("end must be after start")
	}
	if d := r.Video.Duration; d > 0 {
		if r.Start >= d {
			return fmt.Errorf("start is past the end of the video (%s)", timecode.Format(d))
		}
		if r.End > d+1 {
			return fmt.Errorf("end is past the end of the video (%s)", timecode.Format(d))
		}
	}
	return nil
}

func (s *Service) Download(ctx context.Context, r DownloadRequest, onEvent func(ytdlp.Event)) (string, error) {
	if err := r.Validate(); err != nil {
		return "", err
	}
	if err := os.MkdirAll(r.OutDir, 0o755); err != nil {
		return "", fmt.Errorf("create output folder: %w", err)
	}
	tmp, err := os.MkdirTemp("", "vidlet-dl-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	return s.dl.Download(ctx, buildArgs(r, tmp), onEvent)
}

func buildArgs(r DownloadRequest, tmp string) []string {
	name := "%(title).150B [%(id)s]"
	if r.IsClip() {
		end := r.End
		if end == 0 {
			end = r.Video.Duration
		}
		name += " " + rangeTag(r.Start, end)
	}
	args := []string{
		"-P", "home:" + r.OutDir,
		"-P", "temp:" + tmp,
		"-o", name + ".%(ext)s",
		"--force-overwrites",
	}

	switch r.Kind {
	case MediaMP3:
		args = append(args, "-f", "ba/b", "-x", "--audio-format", "mp3", "--audio-quality", "0")
	case MediaM4A:
		args = append(args, "-f", "ba[ext=m4a]/ba/b", "-x", "--audio-format", "m4a")
	default:
		args = append(args, "-f", "bv*+ba/b")
		if r.MaxHeight > 0 {
			// Prefer H.264/AAC at capped sizes: plays everywhere (QuickTime, phones, editors).
			args = append(args, "-S", "res:"+strconv.Itoa(r.MaxHeight)+",vcodec:h264,acodec:aac")
			args = append(args, "--merge-output-format", "mp4")
		} else {
			args = append(args, "--merge-output-format", "mp4/mkv")
		}
	}

	if r.IsClip() {
		end := "inf"
		if r.End > 0 {
			end = strconv.FormatFloat(r.End, 'f', 3, 64)
		}
		args = append(args, "--download-sections", "*"+strconv.FormatFloat(r.Start, 'f', 3, 64)+"-"+end)
		if r.Precise {
			args = append(args, "--force-keyframes-at-cuts")
		}
	}
	return append(args, "--", youtube.WatchURL(r.Video.ID))
}

func rangeTag(start, end float64) string {
	f := func(s float64) string { return strings.ReplaceAll(timecode.Format(s), ":", ".") }
	return "(" + f(start) + "-" + f(end) + ")"
}
