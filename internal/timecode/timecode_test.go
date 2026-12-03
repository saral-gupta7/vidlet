package timecode

import "testing"

func TestParse(t *testing.T) {
	cases := map[string]float64{
		"0":         0,
		"42":        42,
		"90":        90,
		"12.5":      12.5,
		"1:20":      80,
		"01:20.25":  80.25,
		"1:02:03":   3723,
		"1h2m3s":    3723,
		"2m":        120,
		"90s":       90,
		"1h 30m":    5400,
		" 0:05 ":    5,
		"10:00:00":  36000,
		"0:59.999":  59.999,
		"1m30.5s":   90.5,
		"125:00":    7500, // leading component may exceed 59
		"3:00:59.5": 10859.5,
	}
	for in, want := range cases {
		got, err := Parse(in)
		if err != nil || got != want {
			t.Errorf("Parse(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, in := range []string{"", "abc", "1:60", "1::2", "1:2:3:4", "-5", "1.5:30", "h", "5x", "3m2"} {
		if got, err := Parse(in); err == nil {
			t.Errorf("Parse(%q) = %v; want error", in, got)
		}
	}
}

func TestFormat(t *testing.T) {
	cases := map[float64]string{0: "0:00", 5: "0:05", 80.9: "1:20", 3723: "1:02:03"}
	for in, want := range cases {
		if got := Format(in); got != want {
			t.Errorf("Format(%v) = %q; want %q", in, got, want)
		}
	}
	if got := FormatPrecise(80.25); got != "1:20.25" {
		t.Errorf("FormatPrecise = %q", got)
	}
	if got := FormatPrecise(80); got != "1:20" {
		t.Errorf("FormatPrecise = %q", got)
	}
	if got := SRT(3723.4567); got != "01:02:03,457" {
		t.Errorf("SRT = %q", got)
	}
	if got := VTT(1.2); got != "00:00:01.200" {
		t.Errorf("VTT = %q", got)
	}
}
