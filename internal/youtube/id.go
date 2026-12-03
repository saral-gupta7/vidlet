// Package youtube contains helpers for recognising YouTube URLs and IDs.
package youtube

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
)

// ErrInvalidInput is returned when no video ID can be extracted.
var ErrInvalidInput = errors.New("not a YouTube video URL or ID")

var idRe = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)

// IsValidID reports whether s looks like a YouTube video ID.
func IsValidID(s string) bool { return idRe.MatchString(s) }

// ParseVideoID extracts the 11-character video ID from any common YouTube URL
// form (watch, youtu.be, shorts, embed, live, music, mobile) or a bare ID.
func ParseVideoID(input string) (string, error) {
	s := strings.TrimSpace(input)
	if s == "" {
		return "", ErrInvalidInput
	}
	if IsValidID(s) {
		return s, nil
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", ErrInvalidInput
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	host = strings.TrimPrefix(host, "m.")

	var id string
	switch host {
	case "youtu.be":
		id = firstSegment(u.Path)
	case "youtube.com", "music.youtube.com", "youtube-nocookie.com":
		if v := u.Query().Get("v"); v != "" {
			id = v
			break
		}
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(parts) >= 2 {
			switch parts[0] {
			case "shorts", "embed", "live", "v", "e":
				id = parts[1]
			}
		}
	default:
		return "", ErrInvalidInput
	}
	if !IsValidID(id) {
		return "", ErrInvalidInput
	}
	return id, nil
}

// WatchURL returns the canonical watch URL for id.
func WatchURL(id string) string { return "https://www.youtube.com/watch?v=" + id }

func firstSegment(p string) string {
	p = strings.Trim(p, "/")
	if i := strings.IndexByte(p, '/'); i >= 0 {
		p = p[:i]
	}
	return p
}
