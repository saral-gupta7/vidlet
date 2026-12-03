package core

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/saral-gupta7/vidlet/internal/transcript"
	"github.com/saral-gupta7/vidlet/internal/youtube"
	"github.com/saral-gupta7/vidlet/internal/ytdlp"
)

// ErrThumbnailMissing means YouTube has no thumbnail at the requested size.
var ErrThumbnailMissing = errors.New("thumbnail not available at this size")

// Service implements every vidlet feature. It is safe for concurrent use.
type Service struct {
	dl   *ytdlp.Client
	http *http.Client

	mu          sync.Mutex
	videos      map[string]*Video
	inflight    map[string]*call
	transcripts map[string]*transcript.Transcript
}

type call struct {
	done chan struct{}
	v    *Video
	err  error
}

// NewService returns a Service backed by the given yt-dlp client.
func NewService(dl *ytdlp.Client) *Service {
	return &Service{
		dl:          dl,
		http:        &http.Client{Timeout: 30 * time.Second},
		videos:      map[string]*Video{},
		inflight:    map[string]*call{},
		transcripts: map[string]*transcript.Transcript{},
	}
}

// YtDlp exposes the underlying client (for diagnostics).
func (s *Service) YtDlp() *ytdlp.Client { return s.dl }

// Resolve parses a URL/ID and fetches the video's metadata. Results are
// cached for the life of the process and concurrent calls are de-duplicated.
func (s *Service) Resolve(ctx context.Context, input string) (*Video, error) {
	id, err := youtube.ParseVideoID(input)
	if err != nil {
		return nil, err
	}

	s.mu.Lock()
	if v, ok := s.videos[id]; ok {
		s.mu.Unlock()
		return v, nil
	}
	if c, ok := s.inflight[id]; ok {
		s.mu.Unlock()
		select {
		case <-c.done:
			return c.v, c.err
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	c := &call{done: make(chan struct{})}
	s.inflight[id] = c
	s.mu.Unlock()

	info, raw, err := s.dl.Info(ctx, youtube.WatchURL(id))
	if err == nil {
		c.v = newVideo(info, raw)
	}
	c.err = err

	s.mu.Lock()
	delete(s.inflight, id)
	if err == nil {
		s.videos[id] = c.v
	}
	s.mu.Unlock()
	close(c.done)
	return c.v, c.err
}

// ---- thumbnails ---------------------------------------------------------------

// Thumbnail downloads the JPEG bytes for a thumbnail variant.
func (s *Service) Thumbnail(ctx context.Context, id string, t ThumbnailVariant) ([]byte, error) {
	data, status, err := s.get(ctx, t.URL(id))
	if err != nil {
		return nil, err
	}
	if status == http.StatusNotFound {
		return nil, ErrThumbnailMissing
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("thumbnail: HTTP %d", status)
	}
	return data, nil
}

// SaveThumbnail writes a thumbnail into dir and returns the path. With
// fallback, a missing size degrades to the next smaller one.
func (s *Service) SaveThumbnail(ctx context.Context, v *Video, t ThumbnailVariant, dir string, fallback bool) (string, ThumbnailVariant, error) {
	start := 0
	for i, tv := range ThumbnailVariants {
		if tv.Key == t.Key {
			start = i
		}
	}
	for i := start; i < len(ThumbnailVariants); i++ {
		tv := ThumbnailVariants[i]
		data, err := s.Thumbnail(ctx, v.ID, tv)
		if errors.Is(err, ErrThumbnailMissing) && fallback {
			continue
		}
		if err != nil {
			return "", tv, err
		}
		path, err := WriteFile(dir, SafeName(v.Title)+" ["+v.ID+"] "+tv.Key+".jpg", data)
		return path, tv, err
	}
	return "", t, ErrThumbnailMissing
}

// ---- metadata ---------------------------------------------------------------

// SaveMetadata writes yt-dlp's full JSON for v into dir.
func (s *Service) SaveMetadata(v *Video, dir string) (string, error) {
	var buf bytes.Buffer
	if err := indentJSON(&buf, v.Raw); err != nil {
		return "", err
	}
	return WriteFile(dir, SafeName(v.Title)+" ["+v.ID+"].info.json", buf.Bytes())
}

// ---- transcripts ---------------------------------------------------------------

// Transcript fetches and parses a caption track. Caption URLs are fetched
// directly (fast); if that fails, yt-dlp is asked to write the subtitles.
func (s *Service) Transcript(ctx context.Context, v *Video, track CaptionTrack) (*transcript.Transcript, error) {
	key := v.ID + "|" + track.Key()
	s.mu.Lock()
	if t, ok := s.transcripts[key]; ok {
		s.mu.Unlock()
		return t, nil
	}
	s.mu.Unlock()

	segs, err := s.fetchCaptions(ctx, track)
	if err != nil || len(segs) == 0 {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		segs, err = s.captionsViaYtDlp(ctx, v, track)
		if err != nil {
			return nil, err
		}
	}
	t := &transcript.Transcript{VideoID: v.ID, Lang: track.Lang, Name: track.Name, Auto: track.Auto, Segments: segs}
	s.mu.Lock()
	s.transcripts[key] = t
	s.mu.Unlock()
	return t, nil
}

func (s *Service) fetchCaptions(ctx context.Context, track CaptionTrack) ([]transcript.Segment, error) {
	pick := func(ext string, hls bool) *ytdlp.SubtitleFormat {
		for i, f := range track.formats {
			if f.Ext == ext && strings.HasPrefix(f.Protocol, "m3u8") == hls {
				return &track.formats[i]
			}
		}
		return nil
	}
	if f := pick("json3", false); f != nil {
		return s.fetchParse(ctx, f.URL, "json3")
	}
	if f := pick("vtt", false); f != nil {
		return s.fetchParse(ctx, f.URL, "vtt")
	}
	for _, f := range track.formats {
		if strings.HasPrefix(f.Protocol, "m3u8") {
			return s.fetchHLSCaptions(ctx, f.URL)
		}
	}
	return nil, errors.New("no fetchable caption format")
}

// fetchHLSCaptions handles YouTube's newer auto-caption delivery: an HLS
// playlist whose segments are timedtext URLs. Each segment is requested as
// json3 (cleaner than rolling VTT), falling back to VTT.
func (s *Service) fetchHLSCaptions(ctx context.Context, playlistURL string) ([]transcript.Segment, error) {
	data, status, err := s.get(ctx, playlistURL)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("caption playlist: HTTP %d", status)
	}
	var all []transcript.Segment
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.Contains(line, "fmt=vtt") {
			if segs, err := s.fetchParse(ctx, strings.Replace(line, "fmt=vtt", "fmt=json3", 1), "json3"); err == nil && len(segs) > 0 {
				all = append(all, segs...)
				continue
			}
		}
		segs, err := s.fetchParse(ctx, line, "vtt")
		if err != nil {
			return nil, err
		}
		all = append(all, segs...)
	}
	return all, nil
}

func (s *Service) fetchParse(ctx context.Context, url, kind string) ([]transcript.Segment, error) {
	data, status, err := s.get(ctx, url)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK || len(bytes.TrimSpace(data)) == 0 {
		return nil, fmt.Errorf("captions: HTTP %d (%d bytes)", status, len(data))
	}
	return parseCaptions(data, kind)
}

func (s *Service) captionsViaYtDlp(ctx context.Context, v *Video, track CaptionTrack) ([]transcript.Segment, error) {
	dir, err := os.MkdirTemp("", "vidlet-subs-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	path, err := s.dl.WriteSubtitles(ctx, youtube.WatchURL(v.ID), track.Lang, track.Auto, dir)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return parseCaptions(data, strings.TrimPrefix(filepath.Ext(path), "."))
}

func parseCaptions(data []byte, kind string) ([]transcript.Segment, error) {
	if kind == "json3" || bytes.HasPrefix(bytes.TrimSpace(data), []byte("{")) {
		return transcript.ParseJSON3(data)
	}
	return transcript.ParseVTT(data)
}

// ---- http ---------------------------------------------------------------------

func (s *Service) get(ctx context.Context, url string) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; vidlet)")
	resp, err := s.http.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	return data, resp.StatusCode, err
}
