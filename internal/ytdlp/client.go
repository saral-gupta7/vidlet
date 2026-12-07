// Package ytdlp wraps the yt-dlp command line program.
//
// yt-dlp is Python, so it is driven as a subprocess. Every invocation ignores
// the user's yt-dlp config file (so output is predictable) and appends the
// configured extra arguments last (so users can still override behaviour).
package ytdlp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type Client struct {
	Bin                string
	FFmpeg             string // ffmpeg executable or directory ("" = PATH)
	CookiesFromBrowser string // e.g. "firefox", "chrome:Profile 1"
	CookiesFile        string // Netscape cookies.txt
	ExtraArgs          []string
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
