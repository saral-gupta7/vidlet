// Package timecode parses and formats human timestamps like 1:02:03.5.
package timecode

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Parse accepts "SS", "SS.ms", "MM:SS", "HH:MM:SS" (with optional fractional
// seconds) and unit forms such as "1h2m3s", "90s", "2m". It returns seconds.
func Parse(s string) (float64, error) {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" {
		return 0, fmt.Errorf("empty timestamp")
	}
	if strings.ContainsAny(s, "hms") {
		return parseUnits(s)
	}
	parts := strings.Split(s, ":")
	if len(parts) > 3 {
		return 0, fmt.Errorf("invalid timestamp %q", s)
	}
	var total float64
	for i, p := range parts {
		if p == "" {
			return 0, fmt.Errorf("invalid timestamp %q", s)
		}
		v, err := strconv.ParseFloat(p, 64)
		if err != nil || v < 0 || math.IsInf(v, 0) || math.IsNaN(v) {
			return 0, fmt.Errorf("invalid timestamp %q", s)
		}
		// Only the last component may be fractional; minutes/seconds must be < 60
		// when a larger unit precedes them.
		if i < len(parts)-1 && v != math.Trunc(v) {
			return 0, fmt.Errorf("invalid timestamp %q", s)
		}
		if i > 0 && v >= 60 {
			return 0, fmt.Errorf("invalid timestamp %q", s)
		}
		total = total*60 + v
	}
	return total, nil
}

func parseUnits(s string) (float64, error) {
	var total float64
	num := ""
	seen := false
	for _, r := range s {
		switch {
		case (r >= '0' && r <= '9') || r == '.':
			num += string(r)
		case r == 'h' || r == 'm' || r == 's':
			if num == "" {
				return 0, fmt.Errorf("invalid timestamp %q", s)
			}
			v, err := strconv.ParseFloat(num, 64)
			if err != nil {
				return 0, fmt.Errorf("invalid timestamp %q", s)
			}
			switch r {
			case 'h':
				total += v * 3600
			case 'm':
				total += v * 60
			default:
				total += v
			}
			num, seen = "", true
		case r == ' ':
		default:
			return 0, fmt.Errorf("invalid timestamp %q", s)
		}
	}
	if num != "" || !seen {
		return 0, fmt.Errorf("invalid timestamp %q", s)
	}
	return total, nil
}

// Format renders seconds as M:SS or H:MM:SS (fractions dropped).
func Format(sec float64) string {
	if sec < 0 {
		sec = 0
	}
	t := int(sec)
	h, m, s := t/3600, (t%3600)/60, t%60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%d:%02d", m, s)
}

// FormatPrecise renders seconds as M:SS.mmm / H:MM:SS.mmm, trimming a zero fraction.
func FormatPrecise(sec float64) string {
	base := Format(sec)
	ms := int(math.Round((sec - math.Floor(sec)) * 1000))
	if ms == 0 || ms == 1000 {
		return base
	}
	return strings.TrimRight(fmt.Sprintf("%s.%03d", base, ms), "0")
}

// SRT renders HH:MM:SS,mmm.
func SRT(sec float64) string { return clock(sec, ",") }

// VTT renders HH:MM:SS.mmm.
func VTT(sec float64) string { return clock(sec, ".") }

func clock(sec float64, sep string) string {
	if sec < 0 {
		sec = 0
	}
	ms := int64(math.Round(sec * 1000))
	h := ms / 3_600_000
	ms -= h * 3_600_000
	m := ms / 60_000
	ms -= m * 60_000
	s := ms / 1000
	ms -= s * 1000
	return fmt.Sprintf("%02d:%02d:%02d%s%03d", h, m, s, sep, ms)
}
