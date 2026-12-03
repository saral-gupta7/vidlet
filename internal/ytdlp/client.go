// Package ytdlp wraps the yt-dlp command line program.
//
// yt-dlp is Python, so it is driven as a subprocess. Every invocation ignores
// the user's yt-dlp config file (so output is predictable) and appends the
// configured extra arguments last (so users can still override behaviour).
package ytdlp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

// Client runs yt-dlp.
type Client struct {
	Bin                string   // yt-dlp executable
	FFmpeg             string   // ffmpeg executable or directory ("" = PATH)
	CookiesFromBrowser string   // e.g. "firefox", "chrome:Profile 1"
	CookiesFile        string   // Netscape cookies.txt
	ExtraArgs          []string // appended to every invocation
}

// Error is a failure reported by yt-dlp.
type Error struct {
	Msg  string
	Kind ErrorKind
}

// ErrorKind classifies common yt-dlp failures.
type ErrorKind int

const (
	KindUnknown ErrorKind = iota
	KindUnavailable
	KindPrivate
	KindAgeRestricted
	KindBotCheck
	KindLive
	KindNetwork
)

func (e *Error) Error() string { return e.Msg }

// Hint returns a short suggestion for fixing the error, if there is one.
func (e *Error) Hint() string {
	switch e.Kind {
	case KindAgeRestricted, KindPrivate, KindBotCheck:
		return "pass your browser cookies: --cookies-from-browser chrome (or set VIDLET_COOKIES_FROM_BROWSER)"
	case KindNetwork:
		return "check your connection and try again"
	case KindUnknown:
		return "try updating yt-dlp (brew upgrade yt-dlp / yt-dlp -U)"
	}
	return ""
}

func (c *Client) base() []string {
	args := []string{"--ignore-config", "--no-playlist", "--no-color"}
	if c.FFmpeg != "" {
		args = append(args, "--ffmpeg-location", c.FFmpeg)
	}
	if c.CookiesFromBrowser != "" {
		args = append(args, "--cookies-from-browser", c.CookiesFromBrowser)
	}
	if c.CookiesFile != "" {
		args = append(args, "--cookies", c.CookiesFile)
	}
	return args
}

func (c *Client) command(ctx context.Context, args ...string) *exec.Cmd {
	full := append(c.base(), args...)
	full = append(full, c.ExtraArgs...)
	cmd := exec.CommandContext(ctx, c.Bin, full...)
	cmd.Env = append(os.Environ(), "PYTHONUNBUFFERED=1", "PYTHONIOENCODING=utf-8")
	return cmd
}

// Version returns the yt-dlp version string.
func (c *Client) Version(ctx context.Context) (string, error) {
	out, err := exec.CommandContext(ctx, c.Bin, "--version").Output()
	if err != nil {
		return "", fmt.Errorf("run %s: %w", c.Bin, err)
	}
	return strings.TrimSpace(string(out)), nil
}

// Info fetches metadata for url without downloading media. It returns both
// the decoded subset and the raw JSON (handy for "save full metadata").
func (c *Client) Info(ctx context.Context, url string) (*Info, []byte, error) {
	cmd := c.command(ctx, "--dump-single-json", "--skip-download", "--no-warnings", "--", url)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return nil, nil, c.wrapErr(ctx, err, stderr.String())
	}
	var info Info
	if err := json.Unmarshal(stdout.Bytes(), &info); err != nil {
		return nil, nil, fmt.Errorf("decode yt-dlp output: %w", err)
	}
	return &info, stdout.Bytes(), nil
}

// WriteSubtitles downloads one caption track into dir using yt-dlp itself and
// returns the written file. It is the slow-but-robust fallback path.
func (c *Client) WriteSubtitles(ctx context.Context, url, lang string, auto bool, dir string) (string, error) {
	which := "--write-subs"
	if auto {
		which = "--write-auto-subs"
	}
	cmd := c.command(ctx,
		"--skip-download", "--no-warnings", which,
		"--sub-langs", lang, "--sub-format", "json3/vtt/best",
		"-o", filepath.Join(dir, "subs.%(ext)s"), "--", url)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", c.wrapErr(ctx, err, stderr.String())
	}
	matches, _ := filepath.Glob(filepath.Join(dir, "subs.*"))
	if len(matches) == 0 {
		return "", fmt.Errorf("yt-dlp wrote no subtitles for %q", lang)
	}
	return matches[0], nil
}

// ---- downloads ----------------------------------------------------------------

// Event is a progress update from a running download.
type Event struct {
	Stage      Stage
	Downloaded int64
	Total      int64   // 0 when unknown
	Speed      float64 // bytes/sec, 0 when unknown
	ETA        int     // seconds, -1 when unknown
	Message    string  // postprocessor name, etc.
}

// Percent returns completion in [0,1], or -1 when unknown.
func (e Event) Percent() float64 {
	if e.Total <= 0 {
		return -1
	}
	return min(1, float64(e.Downloaded)/float64(e.Total))
}

// Stage is the phase a download is in.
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

// ---- errors -----------------------------------------------------------------

func (c *Client) wrapErr(ctx context.Context, runErr error, stderr string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	var execErr *exec.Error
	if errors.As(runErr, &execErr) {
		return fmt.Errorf("yt-dlp not found (%s): install it with `brew install yt-dlp` or set VIDLET_YTDLP", c.Bin)
	}
	msg := lastErrorLine(stderr)
	if msg == "" {
		msg = fmt.Sprintf("yt-dlp failed: %v", runErr)
	}
	return &Error{Msg: msg, Kind: classify(msg)}
}

func lastErrorLine(stderr string) string {
	var last string
	for _, line := range strings.Split(stderr, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "ERROR:") {
			last = line
		}
	}
	if last == "" {
		return ""
	}
	last = strings.TrimSpace(strings.TrimPrefix(last, "ERROR:"))
	// Drop the "[youtube] <id>: " prefix.
	if strings.HasPrefix(last, "[") {
		if i := strings.Index(last, "]"); i > 0 {
			last = strings.TrimSpace(last[i+1:])
			if j := strings.Index(last, ": "); j >= 0 && j <= 12 {
				last = last[j+2:]
			}
		}
	}
	return last
}

func classify(msg string) ErrorKind {
	m := strings.ToLower(msg)
	switch {
	case strings.Contains(m, "not a bot"), strings.Contains(m, "sign in to confirm"):
		return KindBotCheck
	case strings.Contains(m, "confirm your age"), strings.Contains(m, "age-restricted"), strings.Contains(m, "inappropriate for some users"):
		return KindAgeRestricted
	case strings.Contains(m, "private"), strings.Contains(m, "members-only"), strings.Contains(m, "join this channel"):
		return KindPrivate
	case strings.Contains(m, "unavailable"), strings.Contains(m, "removed"), strings.Contains(m, "does not exist"):
		return KindUnavailable
	case strings.Contains(m, "live event"), strings.Contains(m, "premieres in"):
		return KindLive
	case strings.Contains(m, "unable to download"), strings.Contains(m, "timed out"), strings.Contains(m, "connection"), strings.Contains(m, "resolve host"):
		return KindNetwork
	}
	return KindUnknown
}
