package ytdlp

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

type Error struct {
	Msg  string
	Kind ErrorKind
}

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
