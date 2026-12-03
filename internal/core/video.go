// Package core is vidlet's domain layer: it turns yt-dlp output into a clean
// Video model and implements every feature (metadata, thumbnails, transcripts,
// downloads) independent of any UI.
package core

import (
	"sort"
	"strings"
	"time"

	"golang.org/x/text/language"
	"golang.org/x/text/language/display"

	"github.com/saral-gupta7/vidlet/internal/ytdlp"
)

// Video is the resolved, UI-friendly view of a YouTube video.
type Video struct {
	ID          string
	Title       string
	Description string
	Channel     string
	ChannelURL  string
	Verified    bool
	Uploaded    time.Time // zero when unknown
	Duration    float64   // seconds
	Views       *int64
	Likes       *int64
	Comments    *int64
	Subscribers *int64
	Tags        []string
	Categories  []string
	Chapters    []Chapter
	Captions    []CaptionTrack
	Heights     []int // available video heights, descending
	LiveStatus  string
	AgeLimit    int
	Language    string
	URL         string

	// Raw is yt-dlp's full JSON, kept for "save metadata".
	Raw []byte
}

// Chapter is a titled time range.
type Chapter struct {
	Title string
	Start float64
	End   float64
}

// CaptionTrack is a selectable transcript source.
type CaptionTrack struct {
	Lang    string
	Name    string
	Auto    bool
	formats []ytdlp.SubtitleFormat
}

// Label is a human description such as "English · auto".
func (t CaptionTrack) Label() string {
	name := strings.TrimSuffix(t.Name, " (Original)")
	if name == "" {
		name = languageName(t.Lang)
	}
	if t.Auto {
		return name + " · auto"
	}
	return name
}

// languageName turns "en" / "pt-BR" / "en-orig" into an English display name.
func languageName(code string) string {
	tag, err := language.Parse(strings.TrimSuffix(code, "-orig"))
	if err != nil {
		return code
	}
	if n := display.English.Tags().Name(tag); n != "" {
		return n
	}
	return code
}

// Key uniquely identifies the track.
func (t CaptionTrack) Key() string {
	if t.Auto {
		return "auto:" + t.Lang
	}
	return t.Lang
}

// IsLive reports whether the video is currently streaming.
func (v *Video) IsLive() bool { return v.LiveStatus == "is_live" || v.LiveStatus == "is_upcoming" }

// DefaultCaption picks the most useful caption track, or -1 if there are none.
// Preference: human captions in the video's language, any English human
// captions, any human captions, then auto captions.
func (v *Video) DefaultCaption() int {
	if len(v.Captions) == 0 {
		return -1
	}
	score := func(t CaptionTrack) int {
		s := 0
		if !t.Auto {
			s += 100
		}
		base := strings.SplitN(t.Lang, "-", 2)[0]
		if v.Language != "" && base == strings.SplitN(v.Language, "-", 2)[0] {
			s += 10
		}
		if base == "en" {
			s += 5
		}
		return s
	}
	best := 0
	for i, t := range v.Captions {
		if score(t) > score(v.Captions[best]) {
			best = i
		}
	}
	return best
}

// FindCaption returns the index of the track with lang (preferring human
// captions unless auto is requested), or -1.
func (v *Video) FindCaption(lang string, auto bool) int {
	fallback := -1
	for i, t := range v.Captions {
		if !strings.EqualFold(t.Lang, lang) && !strings.EqualFold(strings.TrimSuffix(t.Lang, "-orig"), lang) {
			continue
		}
		if t.Auto == auto {
			return i
		}
		if fallback < 0 {
			fallback = i
		}
	}
	return fallback
}

func newVideo(info *ytdlp.Info, raw []byte) *Video {
	v := &Video{
		ID:          info.ID,
		Title:       info.Title,
		Description: info.Description,
		Channel:     firstNonEmpty(info.Channel, info.Uploader),
		ChannelURL:  info.ChannelURL,
		Verified:    info.ChannelIsVerified,
		Duration:    info.Duration,
		Views:       info.ViewCount,
		Likes:       info.LikeCount,
		Comments:    info.CommentCount,
		Subscribers: info.ChannelFollowerCount,
		Tags:        info.Tags,
		Categories:  info.Categories,
		LiveStatus:  info.LiveStatus,
		AgeLimit:    info.AgeLimit,
		Language:    info.Language,
		URL:         firstNonEmpty(info.WebpageURL, "https://www.youtube.com/watch?v="+info.ID),
		Raw:         raw,
	}
	if t, err := time.Parse("20060102", info.UploadDate); err == nil {
		v.Uploaded = t
	}
	for _, c := range info.Chapters {
		v.Chapters = append(v.Chapters, Chapter{Title: c.Title, Start: c.StartTime, End: c.EndTime})
	}

	seen := map[int]bool{}
	for _, f := range info.Formats {
		if f.HasVideo() && f.Height > 0 && !seen[f.Height] {
			seen[f.Height] = true
			v.Heights = append(v.Heights, f.Height)
		}
	}
	sort.Sort(sort.Reverse(sort.IntSlice(v.Heights)))

	v.Captions = captionTracks(info)
	return v
}

// captionTracks lists every human caption track plus the original-language
// auto captions. YouTube also offers ~100 machine translations of the auto
// track; those are noise in a picker, so they are skipped.
func captionTracks(info *ytdlp.Info) []CaptionTrack {
	var out []CaptionTrack
	for _, lang := range sortedKeys(info.Subtitles) {
		if lang == "live_chat" {
			continue
		}
		fs := info.Subtitles[lang]
		out = append(out, CaptionTrack{Lang: lang, Name: trackName(fs), formats: fs})
	}

	auto := info.AutomaticCaptions
	var picks []string
	for _, lang := range sortedKeys(auto) {
		if strings.HasSuffix(lang, "-orig") {
			picks = append(picks, lang)
		}
	}
	if len(picks) == 0 {
		for _, want := range []string{info.Language, "en"} {
			if want == "" {
				continue
			}
			if _, ok := auto[want]; ok {
				picks = append(picks, want)
				break
			}
		}
	}
	if len(picks) == 0 && len(auto) > 0 && len(auto) <= 3 {
		picks = sortedKeys(auto) // tiny list: no translation spam, keep all
	}
	for _, lang := range picks {
		fs := auto[lang]
		out = append(out, CaptionTrack{Lang: lang, Name: trackName(fs), Auto: true, formats: fs})
	}
	return out
}

func trackName(fs []ytdlp.SubtitleFormat) string {
	for _, f := range fs {
		if f.Name != "" {
			return f.Name
		}
	}
	return ""
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func firstNonEmpty(xs ...string) string {
	for _, x := range xs {
		if x != "" {
			return x
		}
	}
	return ""
}

// ---- thumbnails ---------------------------------------------------------------

// ThumbnailVariant is one of YouTube's standard thumbnail renditions.
type ThumbnailVariant struct {
	Key    string // e.g. "maxres"
	Label  string
	File   string // e.g. "maxresdefault"
	Width  int
	Height int
}

// ThumbnailVariants is ordered from largest to smallest.
var ThumbnailVariants = []ThumbnailVariant{
	{Key: "maxres", Label: "Max res", File: "maxresdefault", Width: 1280, Height: 720},
	{Key: "sd", Label: "Standard", File: "sddefault", Width: 640, Height: 480},
	{Key: "hq", Label: "High", File: "hqdefault", Width: 480, Height: 360},
	{Key: "mq", Label: "Medium", File: "mqdefault", Width: 320, Height: 180},
}

// FindThumbnailVariant looks a variant up by key.
func FindThumbnailVariant(key string) (ThumbnailVariant, bool) {
	for _, t := range ThumbnailVariants {
		if strings.EqualFold(t.Key, key) {
			return t, true
		}
	}
	return ThumbnailVariant{}, false
}

// URL returns the image URL for video id.
func (t ThumbnailVariant) URL(id string) string {
	return "https://i.ytimg.com/vi/" + id + "/" + t.File + ".jpg"
}
