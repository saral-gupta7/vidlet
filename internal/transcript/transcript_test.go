package transcript

import (
	"strings"
	"testing"
)

func TestParseJSON3(t *testing.T) {
	data := []byte(`{"events":[
		{"tStartMs":0,"dDurationMs":5000},
		{"tStartMs":1200,"dDurationMs":2160,"segs":[{"utf8":"All right, so here we are,\nin front"},{"utf8":" of the &amp; elephants"}]},
		{"tStartMs":3000,"dDurationMs":100,"aAppend":1,"segs":[{"utf8":"\n"}]},
		{"tStartMs":5318,"dDurationMs":2656,"segs":[{"utf8":"long trunks"}]}
	]}`)
	segs, err := ParseJSON3(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(segs) != 2 {
		t.Fatalf("got %d segments: %+v", len(segs), segs)
	}
	if segs[0].Text != "All right, so here we are, in front of the & elephants" {
		t.Errorf("text = %q", segs[0].Text)
	}
	if segs[0].Start != 1.2 || segs[0].End != 3.36 {
		t.Errorf("times = %v-%v", segs[0].Start, segs[0].End)
	}
}

func TestParseVTTRollingAutoCaptions(t *testing.T) {
	// Shape of YouTube's auto-generated VTT: each cue repeats the prior line.
	data := []byte(`WEBVTT
Kind: captions
Language: en

00:00:00.160 --> 00:00:02.869 align:start position:0%

hello<00:00:00.480><c> world</c><00:00:00.880><c> this</c>

00:00:02.869 --> 00:00:02.879 align:start position:0%
hello world this


00:00:02.879 --> 00:00:05.110 align:start position:0%
hello world this
is<00:00:03.120><c> a</c><00:00:03.360><c> test</c>

00:00:05.110 --> 00:00:05.120 align:start position:0%
is a test

WEBVTT

00:00:06.000 --> 00:00:07.000
second segment file
`)
	segs, err := ParseVTT(data)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, s := range segs {
		got = append(got, s.Text)
	}
	want := []string{"hello world this", "is a test", "second segment file"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %q, want %q", got, want)
	}
	if segs[1].Start != 2.879 {
		t.Errorf("start = %v", segs[1].Start)
	}
}

func TestRender(t *testing.T) {
	tr := &Transcript{VideoID: "x", Lang: "en", Segments: []Segment{
		{Start: 1.2, End: 3.36, Text: "Hello"},
		{Start: 3.5, End: 4, Text: "there"},
		{Start: 10, End: 12, Text: "Later"},
	}}
	srt, _ := tr.Render(FormatSRT, false)
	if !strings.HasPrefix(srt, "1\n00:00:01,200 --> 00:00:03,360\nHello\n\n2\n") {
		t.Errorf("srt:\n%s", srt)
	}
	vtt, _ := tr.Render(FormatVTT, false)
	if !strings.HasPrefix(vtt, "WEBVTT\n\n00:00:01.200 --> 00:00:03.360\nHello\n") {
		t.Errorf("vtt:\n%s", vtt)
	}
	if got := tr.Text(false); got != "Hello there\n\nLater\n" {
		t.Errorf("text = %q", got)
	}
	if got := tr.Text(true); !strings.HasPrefix(got, "[0:01] Hello\n[0:03] there\n") {
		t.Errorf("text ts = %q", got)
	}
	if tr.WordCount() != 3 {
		t.Errorf("words = %d", tr.WordCount())
	}
}
