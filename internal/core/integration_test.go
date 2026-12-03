//go:build integration

// Run with: go test -tags integration ./internal/core -v
// Needs network access plus yt-dlp and ffmpeg on PATH.
package core

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/saral-gupta7/vidlet/internal/ytdlp"
)

const zoo = "https://youtu.be/jNQXAC9IVRw" // "Me at the zoo", 19s

func TestIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	svc := NewService(&ytdlp.Client{Bin: "yt-dlp"})

	v, err := svc.Resolve(ctx, zoo)
	if err != nil {
		t.Fatal(err)
	}
	if v.Title != "Me at the zoo" || v.Duration < 18 || len(v.Chapters) == 0 {
		t.Fatalf("unexpected video: %+v", v)
	}
	for _, c := range v.Captions {
		t.Logf("caption track: %s", c.Label())
	}

	for _, auto := range []bool{false, true} {
		i := v.FindCaption("en", auto)
		if i < 0 {
			t.Fatalf("no en track (auto=%v)", auto)
		}
		tr, err := svc.Transcript(ctx, v, v.Captions[i])
		if err != nil {
			t.Fatalf("transcript auto=%v: %v", auto, err)
		}
		text := tr.Text(false)
		if !strings.Contains(strings.ToLower(text), "elephants") {
			t.Errorf("transcript auto=%v: %q", auto, text)
		}
	}

	data, err := svc.Thumbnail(ctx, v.ID, ThumbnailVariants[2])
	if err != nil || len(data) < 1000 {
		t.Fatalf("thumbnail: %v (%d bytes)", err, len(data))
	}

	dir := t.TempDir()
	var events int
	path, err := svc.Download(ctx, DownloadRequest{Video: v, Kind: MediaVideo, MaxHeight: 360, Start: 3, End: 8, OutDir: dir},
		func(ytdlp.Event) { events++ })
	if err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(path)
	if err != nil || st.Size() == 0 {
		t.Fatalf("clip file: %v", err)
	}
	t.Logf("clip: %s (%d bytes, %d events)", path, st.Size(), events)
}
