package ytdlp

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
)

type Event struct {
	Stage      Stage
	Downloaded int64
	Total      int64   // 0 when unknown
	Speed      float64 // bytes/sec, 0 when unknown
	ETA        int     // seconds, -1 when unknown
	Message    string
}

// Percent returns completion in [0,1], or -1 when unknown.
func (e Event) Percent() float64 {
	if e.Total <= 0 {
		return -1
	}
	return min(1, float64(e.Downloaded)/float64(e.Total))
}

type Stage string

const (
	StageStarting    Stage = "starting"
	StageDownloading Stage = "downloading"
	StageProcessing  Stage = "processing"
	StageDone        Stage = "done"
)

const (
	markDL   = "__VIDLET_DL__ "
	markPP   = "__VIDLET_PP__ "
	markFile = "__VIDLET_FILE__ "
)

// Download runs yt-dlp with args (format selection, output template, url…)
// and reports progress through onEvent. It returns the final file path.
func (c *Client) Download(ctx context.Context, args []string, onEvent func(Event)) (string, error) {
	all := []string{
		"--newline", "--quiet", "--progress", "--no-warnings", "--no-part",
		"--progress-template", "download:" + markDL +
			"%(progress.status)s|%(progress.downloaded_bytes)s|%(progress.total_bytes)s|" +
			"%(progress.total_bytes_estimate)s|%(progress.speed)s|%(progress.eta)s",
		"--progress-template", "postprocess:" + markPP + "%(progress.postprocessor)s|%(progress.status)s",
		"--print", "after_move:" + markFile + "%(filepath)s",
	}
	all = append(all, args...)
	cmd := c.command(ctx, all...)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return "", err
	}
	if onEvent == nil {
		onEvent = func(Event) {}
	}
	onEvent(Event{Stage: StageStarting, ETA: -1})
	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("start yt-dlp: %w", err)
	}

	var (
		mu       sync.Mutex
		filePath string
		errTail  []string
		wg       sync.WaitGroup
	)
	scan := func(r io.Reader) {
		defer wg.Done()
		sc := bufio.NewScanner(r)
		sc.Buffer(make([]byte, 64*1024), 1024*1024)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			switch {
			case strings.HasPrefix(line, markDL):
				if ev, ok := parseDownloadLine(strings.TrimPrefix(line, markDL)); ok {
					onEvent(ev)
				}
			case strings.HasPrefix(line, markPP):
				name, _, _ := strings.Cut(strings.TrimPrefix(line, markPP), "|")
				onEvent(Event{Stage: StageProcessing, Message: humanPostprocessor(name), ETA: -1})
			case strings.HasPrefix(line, markFile):
				mu.Lock()
				filePath = strings.TrimPrefix(line, markFile)
				mu.Unlock()
			case line != "":
				mu.Lock()
				errTail = append(errTail, line)
				if len(errTail) > 20 {
					errTail = errTail[1:]
				}
				mu.Unlock()
			}
		}
	}
	wg.Add(2)
	go scan(stdout)
	go scan(stderr)
	wg.Wait()

	if err := cmd.Wait(); err != nil {
		return "", c.wrapErr(ctx, err, strings.Join(errTail, "\n"))
	}
	if filePath == "" {
		return "", errors.New("yt-dlp finished but reported no output file")
	}
	onEvent(Event{Stage: StageDone, ETA: -1})
	return filePath, nil
}

func parseDownloadLine(s string) (Event, bool) {
	parts := strings.Split(s, "|")
	if len(parts) != 6 {
		return Event{}, false
	}
	ev := Event{Stage: StageDownloading, ETA: -1}
	ev.Downloaded = parseInt(parts[1])
	ev.Total = parseInt(parts[2])
	if ev.Total == 0 {
		ev.Total = parseInt(parts[3])
	}
	ev.Speed, _ = strconv.ParseFloat(parts[4], 64)
	if eta := parseInt(parts[5]); parts[5] != "NA" {
		ev.ETA = int(eta)
	}
	return ev, true
}

func parseInt(s string) int64 {
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	return int64(f)
}

func humanPostprocessor(name string) string {
	switch name {
	case "Merger":
		return "merging streams"
	case "ExtractAudio":
		return "converting audio"
	case "FFmpegVideoRemuxer", "VideoRemuxer":
		return "remuxing"
	case "MoveFiles":
		return "finishing"
	case "FixupM3u8", "FixupM4a", "FixupStretched", "FixupDuplicateMoov", "FixupTimestamp":
		return "fixing container"
	case "EmbedThumbnail":
		return "embedding cover"
	case "FFmpegMetadata", "Metadata":
		return "writing metadata"
	}
	if name == "" {
		return "processing"
	}
	return strings.ToLower(name)
}
