// Package config resolves ytzap settings from flags, environment variables
// and defaults (in that order of precedence).
package config

import (
	"os"
	"path/filepath"
	"strings"
)

// Config holds runtime settings.
type Config struct {
	OutDir             string
	YtDlp              string
	FFmpeg             string
	CookiesFromBrowser string
	CookiesFile        string
	YtDlpArgs          []string
	Theme              string
	Images             string // auto | kitty | blocks
}

// Environment variable names.
const (
	EnvOutDir   = "YTZAP_OUTPUT"
	EnvYtDlp    = "YTZAP_YTDLP"
	EnvFFmpeg   = "YTZAP_FFMPEG"
	EnvCookieBr = "YTZAP_COOKIES_FROM_BROWSER"
	EnvCookies  = "YTZAP_COOKIES"
	EnvArgs     = "YTZAP_YTDLP_ARGS"
	EnvTheme    = "YTZAP_THEME"
	EnvImages   = "YTZAP_IMAGES"
)

// Defaults returns settings from the environment, then the settings file,
// then built-in fallbacks.
func Defaults() Config {
	saved, _ := LoadSettings()
	c := Config{
		OutDir:             firstNonEmpty(os.Getenv(EnvOutDir), saved.OutDir),
		Theme:              firstNonEmpty(os.Getenv(EnvTheme), saved.Theme),
		Images:             firstNonEmpty(os.Getenv(EnvImages), saved.Images, "auto"),
		YtDlp:              envOr(EnvYtDlp, "yt-dlp"),
		FFmpeg:             os.Getenv(EnvFFmpeg),
		CookiesFromBrowser: os.Getenv(EnvCookieBr),
		CookiesFile:        os.Getenv(EnvCookies),
		YtDlpArgs:          strings.Fields(os.Getenv(EnvArgs)),
	}
	if c.OutDir == "" {
		c.OutDir = DefaultOutDir()
	}
	return c
}

// DefaultOutDir is ~/Downloads/ytzap, or ~/ytzap when there is no Downloads.
func DefaultOutDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "ytzap"
	}
	if st, err := os.Stat(filepath.Join(home, "Downloads")); err == nil && st.IsDir() {
		return filepath.Join(home, "Downloads", "ytzap")
	}
	return filepath.Join(home, "ytzap")
}

// ExpandHome turns a leading ~ into the home directory and makes p absolute.
func ExpandHome(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			p = filepath.Join(home, strings.TrimPrefix(p, "~"))
		}
	}
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return p
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func firstNonEmpty(xs ...string) string {
	for _, x := range xs {
		if x != "" {
			return x
		}
	}
	return ""
}
