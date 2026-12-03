package ytdlp

import "testing"

func TestParseDownloadLine(t *testing.T) {
	ev, ok := parseDownloadLine("downloading|1048576|NA|4194304|524288.5|6")
	if !ok {
		t.Fatal("not parsed")
	}
	if ev.Downloaded != 1048576 || ev.Total != 4194304 || ev.ETA != 6 || ev.Speed != 524288.5 {
		t.Errorf("unexpected %+v", ev)
	}
	if p := ev.Percent(); p != 0.25 {
		t.Errorf("percent = %v", p)
	}
	ev, _ = parseDownloadLine("finished|277100|277100|NA|738480.7|NA")
	if ev.ETA != -1 || ev.Percent() != 1 {
		t.Errorf("unexpected %+v", ev)
	}
	if _, ok := parseDownloadLine("garbage"); ok {
		t.Error("parsed garbage")
	}
}

func TestLastErrorLine(t *testing.T) {
	stderr := "WARNING: something\nERROR: [youtube] dQw4w9WgXcQ: Video unavailable. This video is private\n"
	got := lastErrorLine(stderr)
	if got != "Video unavailable. This video is private" {
		t.Errorf("got %q", got)
	}
	if classify(got) != KindPrivate {
		t.Errorf("kind = %v", classify(got))
	}
	if k := classify("Sign in to confirm you're not a bot"); k != KindBotCheck {
		t.Errorf("kind = %v", k)
	}
}
