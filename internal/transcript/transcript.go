// Package transcript parses YouTube caption payloads (json3, WebVTT) into
// segments and renders them as plain text, SRT, WebVTT or JSON.
package transcript

import (
	"bufio"
	"encoding/json"
	"fmt"
	"html"
	"regexp"
	"sort"
	"strings"

	"github.com/saral-gupta7/vidlet/internal/timecode"
)

// Segment is one caption cue.
type Segment struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Text  string  `json:"text"`
}

// Transcript is a parsed caption track.
type Transcript struct {
	VideoID  string    `json:"videoId"`
	Lang     string    `json:"lang"`
	Name     string    `json:"name,omitempty"`
	Auto     bool      `json:"auto"`
	Segments []Segment `json:"segments"`
}

// Format is an output format.
type Format string

const (
	FormatText Format = "txt"
	FormatSRT  Format = "srt"
	FormatVTT  Format = "vtt"
	FormatJSON Format = "json"
)

// Formats lists all supported formats in display order.
var Formats = []Format{FormatText, FormatSRT, FormatVTT, FormatJSON}

// ParseFormat validates a format name.
func ParseFormat(s string) (Format, error) {
	for _, f := range Formats {
		if strings.EqualFold(s, string(f)) {
			return f, nil
		}
	}
	if strings.EqualFold(s, "text") {
		return FormatText, nil
	}
	return "", fmt.Errorf("unknown transcript format %q (want txt, srt, vtt or json)", s)
}

// ---- json3 ------------------------------------------------------------------

type json3Doc struct {
	Events []struct {
		TStartMs    int64 `json:"tStartMs"`
		DDurationMs int64 `json:"dDurationMs"`
		Segs        []struct {
			UTF8 string `json:"utf8"`
		} `json:"segs"`
	} `json:"events"`
}

// ParseJSON3 parses YouTube's json3 caption format.
func ParseJSON3(data []byte) ([]Segment, error) {
	var doc json3Doc
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("parse json3: %w", err)
	}
	out := make([]Segment, 0, len(doc.Events))
	for _, ev := range doc.Events {
		if len(ev.Segs) == 0 {
			continue
		}
		var b strings.Builder
		for _, s := range ev.Segs {
			b.WriteString(s.UTF8)
		}
		text := cleanText(b.String())
		if text == "" {
			continue
		}
		out = append(out, Segment{
			Start: float64(ev.TStartMs) / 1000,
			End:   float64(ev.TStartMs+ev.DDurationMs) / 1000,
			Text:  text,
		})
	}
	return normalize(out), nil
}

// ---- WebVTT -----------------------------------------------------------------

var (
	tagRe    = regexp.MustCompile(`<[^>]*>`)
	cueTime  = regexp.MustCompile(`^(\S+)\s+-->\s+(\S+)`)
	spacesRe = regexp.MustCompile(`\s+`)
)

// ParseVTT parses WebVTT, including YouTube's "rolling" auto-caption style in
// which every cue repeats the previous line; repeated lines are dropped. Input
// may be several concatenated VTT documents (HLS segments).
func ParseVTT(data []byte) ([]Segment, error) {
	type cue struct {
		start, end float64
		lines      []string
	}
	var cues []cue
	sc := bufio.NewScanner(strings.NewReader(string(data)))
	sc.Buffer(make([]byte, 1024*1024), 16*1024*1024)
	var cur *cue
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), "\r")
		if m := cueTime.FindStringSubmatch(line); m != nil {
			st, err1 := parseVTTTime(m[1])
			en, err2 := parseVTTTime(m[2])
			if err1 != nil || err2 != nil {
				cur = nil
				continue
			}
			cues = append(cues, cue{start: st, end: en})
			cur = &cues[len(cues)-1]
			continue
		}
		if strings.TrimSpace(line) == "" {
			cur = nil
			continue
		}
		if cur != nil {
			cur.lines = append(cur.lines, line)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("parse vtt: %w", err)
	}

	var out []Segment
	var recent []string // last emitted lines, for rolling-caption dedupe
	for _, c := range cues {
		for _, raw := range c.lines {
			text := cleanText(tagRe.ReplaceAllString(raw, ""))
			if text == "" || contains(recent, text) {
				continue
			}
			out = append(out, Segment{Start: c.start, End: c.end, Text: text})
			recent = append(recent, text)
			if len(recent) > 3 {
				recent = recent[1:]
			}
		}
	}
	return normalize(out), nil
}

func parseVTTTime(s string) (float64, error) {
	return timecode.Parse(strings.ReplaceAll(s, ",", "."))
}

// ---- rendering ----------------------------------------------------------------

// Render writes the transcript in the requested format.
func (t *Transcript) Render(f Format, timestamps bool) (string, error) {
	switch f {
	case FormatText:
		return t.Text(timestamps), nil
	case FormatSRT:
		var b strings.Builder
		for i, s := range t.Segments {
			fmt.Fprintf(&b, "%d\n%s --> %s\n%s\n\n", i+1, timecode.SRT(s.Start), timecode.SRT(s.End), s.Text)
		}
		return b.String(), nil
	case FormatVTT:
		var b strings.Builder
		b.WriteString("WEBVTT\n\n")
		for _, s := range t.Segments {
			fmt.Fprintf(&b, "%s --> %s\n%s\n\n", timecode.VTT(s.Start), timecode.VTT(s.End), s.Text)
		}
		return b.String(), nil
	case FormatJSON:
		data, err := json.MarshalIndent(t, "", "  ")
		if err != nil {
			return "", err
		}
		return string(data) + "\n", nil
	}
	return "", fmt.Errorf("unknown format %q", f)
}

// Text renders the transcript as prose. With timestamps every segment gets its
// own "[m:ss] " line; without, segments are joined into paragraphs.
func (t *Transcript) Text(timestamps bool) string {
	var b strings.Builder
	if timestamps {
		for _, s := range t.Segments {
			fmt.Fprintf(&b, "[%s] %s\n", timecode.Format(s.Start), s.Text)
		}
		return b.String()
	}
	for i, s := range t.Segments {
		if i > 0 {
			// Start a new paragraph after long pauses, otherwise keep flowing.
			if s.Start-t.Segments[i-1].End > 2.5 {
				b.WriteString("\n\n")
			} else {
				b.WriteByte(' ')
			}
		}
		b.WriteString(s.Text)
	}
	b.WriteByte('\n')
	return b.String()
}

// WordCount returns an approximate number of words.
func (t *Transcript) WordCount() int {
	n := 0
	for _, s := range t.Segments {
		n += len(strings.Fields(s.Text))
	}
	return n
}

// ---- helpers -------------------------------------------------------------------

func cleanText(s string) string {
	s = html.UnescapeString(s)
	s = strings.ReplaceAll(s, "​", "")
	return strings.TrimSpace(spacesRe.ReplaceAllString(s, " "))
}

// normalize sorts segments, clamps overlapping ends and drops exact duplicates.
func normalize(in []Segment) []Segment {
	sort.SliceStable(in, func(i, j int) bool { return in[i].Start < in[j].Start })
	out := in[:0]
	for _, s := range in {
		if n := len(out); n > 0 && out[n-1].Text == s.Text && s.Start-out[n-1].Start < 0.05 {
			continue
		}
		if s.End < s.Start {
			s.End = s.Start
		}
		out = append(out, s)
	}
	for i := 0; i+1 < len(out); i++ {
		if out[i].End > out[i+1].Start {
			out[i].End = out[i+1].Start
		}
	}
	return out
}

func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}
