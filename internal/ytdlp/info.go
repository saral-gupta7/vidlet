package ytdlp

// Info is the subset of yt-dlp's --dump-single-json output that vidlet uses.
type Info struct {
	ID                   string                      `json:"id"`
	Title                string                      `json:"title"`
	Description          string                      `json:"description"`
	Channel              string                      `json:"channel"`
	ChannelID            string                      `json:"channel_id"`
	ChannelURL           string                      `json:"channel_url"`
	ChannelFollowerCount *int64                      `json:"channel_follower_count"`
	ChannelIsVerified    bool                        `json:"channel_is_verified"`
	Uploader             string                      `json:"uploader"`
	UploaderID           string                      `json:"uploader_id"`
	UploadDate           string                      `json:"upload_date"` // YYYYMMDD
	Timestamp            *int64                      `json:"timestamp"`
	Duration             float64                     `json:"duration"`
	ViewCount            *int64                      `json:"view_count"`
	LikeCount            *int64                      `json:"like_count"`
	CommentCount         *int64                      `json:"comment_count"`
	Tags                 []string                    `json:"tags"`
	Categories           []string                    `json:"categories"`
	Thumbnails           []Thumbnail                 `json:"thumbnails"`
	Chapters             []Chapter                   `json:"chapters"`
	Subtitles            map[string][]SubtitleFormat `json:"subtitles"`
	AutomaticCaptions    map[string][]SubtitleFormat `json:"automatic_captions"`
	Formats              []Format                    `json:"formats"`
	LiveStatus           string                      `json:"live_status"`
	Availability         string                      `json:"availability"`
	AgeLimit             int                         `json:"age_limit"`
	Language             string                      `json:"language"`
	WebpageURL           string                      `json:"webpage_url"`
	AspectRatio          float64                     `json:"aspect_ratio"`
}

type Thumbnail struct {
	ID     string `json:"id"`
	URL    string `json:"url"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

type Chapter struct {
	Title     string  `json:"title"`
	StartTime float64 `json:"start_time"`
	EndTime   float64 `json:"end_time"`
}

type SubtitleFormat struct {
	Ext      string `json:"ext"`
	URL      string `json:"url"`
	Name     string `json:"name"`
	Protocol string `json:"protocol"`
}

type Format struct {
	FormatID       string  `json:"format_id"`
	Ext            string  `json:"ext"`
	VCodec         string  `json:"vcodec"`
	ACodec         string  `json:"acodec"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	FPS            float64 `json:"fps"`
	TBR            float64 `json:"tbr"`
	ABR            float64 `json:"abr"`
	Filesize       int64   `json:"filesize"`
	FilesizeApprox int64   `json:"filesize_approx"`
	FormatNote     string  `json:"format_note"`
	DynamicRange   string  `json:"dynamic_range"`
}

func (f Format) HasVideo() bool { return f.VCodec != "" && f.VCodec != "none" }

func (f Format) HasAudio() bool { return f.ACodec != "" && f.ACodec != "none" }
