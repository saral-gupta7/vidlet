package youtube

import "testing"

func TestParseVideoID(t *testing.T) {
	const id = "jNQXAC9IVRw"
	ok := []string{
		id,
		"  " + id + "\n",
		"https://www.youtube.com/watch?v=" + id,
		"https://www.youtube.com/watch?v=" + id + "&t=42s&list=PL123",
		"youtube.com/watch?v=" + id,
		"https://m.youtube.com/watch?v=" + id,
		"https://music.youtube.com/watch?v=" + id,
		"https://youtu.be/" + id,
		"https://youtu.be/" + id + "?si=abc&t=3",
		"https://www.youtube.com/shorts/" + id,
		"https://www.youtube.com/embed/" + id,
		"https://www.youtube.com/live/" + id + "?feature=share",
		"https://www.youtube-nocookie.com/embed/" + id,
	}
	for _, in := range ok {
		got, err := ParseVideoID(in)
		if err != nil || got != id {
			t.Errorf("ParseVideoID(%q) = %q, %v; want %q", in, got, err, id)
		}
	}

	bad := []string{
		"",
		"hello",
		"https://example.com/watch?v=" + id,
		"https://www.youtube.com/@somechannel",
		"https://www.youtube.com/watch?v=short",
		"https://youtu.be/",
	}
	for _, in := range bad {
		if got, err := ParseVideoID(in); err == nil {
			t.Errorf("ParseVideoID(%q) = %q; want error", in, got)
		}
	}
}
