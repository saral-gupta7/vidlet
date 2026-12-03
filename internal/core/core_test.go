package core

import (
	"strings"
	"testing"

	"github.com/saral-gupta7/vidlet/internal/ytdlp"
)

func TestBuildArgsClip(t *testing.T) {
	v := &Video{ID: "jNQXAC9IVRw", Duration: 19}
	args := strings.Join(buildArgs(DownloadRequest{Video: v, Kind: MediaVideo, MaxHeight: 720, Start: 3, End: 8, Precise: true, OutDir: "/out"}, "/tmp/x"), " ")
	for _, want := range []string{"home:/out", "temp:/tmp/x", "--download-sections *3.000-8.000", "--force-keyframes-at-cuts", "res:720,vcodec:h264", "(0.03-0.08).%(ext)s", "-- https://www.youtube.com/watch?v=jNQXAC9IVRw"} {
		if !strings.Contains(args, want) {
			t.Errorf("args missing %q:\n%s", want, args)
		}
	}

	full := strings.Join(buildArgs(DownloadRequest{Video: v, Kind: MediaMP3, End: 19, OutDir: "/out"}, "/t"), " ")
	if strings.Contains(full, "--download-sections") {
		t.Errorf("full download should not have sections: %s", full)
	}
	if !strings.Contains(full, "--audio-format mp3") {
		t.Errorf("missing mp3: %s", full)
	}
}

func TestValidate(t *testing.T) {
	v := &Video{ID: "x", Duration: 60}
	bad := []DownloadRequest{
		{Video: v, Start: 10, End: 5},
		{Video: v, Start: 70},
		{Video: v, End: 90},
		{Video: &Video{LiveStatus: "is_live"}},
	}
	for _, r := range bad {
		if r.Validate() == nil {
			t.Errorf("expected error for %+v", r)
		}
	}
	if err := (DownloadRequest{Video: v, Start: 10, End: 20}).Validate(); err != nil {
		t.Error(err)
	}
}

func TestCaptionTracks(t *testing.T) {
	info := &ytdlp.Info{
		Language:  "en",
		Subtitles: map[string][]ytdlp.SubtitleFormat{"de": {{Ext: "json3", Name: "German"}}, "live_chat": {{}}},
		AutomaticCaptions: map[string][]ytdlp.SubtitleFormat{
			"en-orig": {{Ext: "vtt", Name: "English (Original)"}}, "en": {{Ext: "vtt"}}, "fr": {{Ext: "vtt"}}, "ja": {{Ext: "vtt"}},
		},
	}
	v := newVideo(info, nil)
	if len(v.Captions) != 2 {
		t.Fatalf("tracks = %+v", v.Captions)
	}
	if v.Captions[1].Label() != "English · auto" {
		t.Errorf("label = %q", v.Captions[1].Label())
	}
	if i := v.DefaultCaption(); v.Captions[i].Lang != "de" {
		t.Errorf("default = %v", v.Captions[i])
	}
	if i := v.FindCaption("en", true); i != 1 {
		t.Errorf("find = %d", i)
	}
}

func TestFormatting(t *testing.T) {
	if got := HumanCount(380_412_000); got != "380.4M" {
		t.Error(got)
	}
	if got := HumanCount(1000); got != "1K" {
		t.Error(got)
	}
	if got := Grouped(1234567); got != "1,234,567" {
		t.Error(got)
	}
	if got := SafeName(`a/b:c?  `); got != "a_b_c_" {
		t.Error(got)
	}
	if got := HumanBytes(1536); got != "1.5 KiB" {
		t.Error(got)
	}
}
