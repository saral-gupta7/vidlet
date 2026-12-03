package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// Settings are user preferences persisted between runs.
type Settings struct {
	Theme  string `json:"theme,omitempty"`
	Images string `json:"images,omitempty"` // auto | kitty | blocks
	OutDir string `json:"output,omitempty"`
}

// SettingsPath is $XDG_CONFIG_HOME/vidlet/config.json (default ~/.config/vidlet).
func SettingsPath() string {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "vidlet", "config.json")
}

// LoadSettings reads the settings file; a missing file is not an error.
func LoadSettings() (Settings, error) {
	var s Settings
	p := SettingsPath()
	if p == "" {
		return s, nil
	}
	data, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	return s, json.Unmarshal(data, &s)
}

// SaveSettings merges fn's changes into the settings file.
func SaveSettings(fn func(*Settings)) error {
	s, _ := LoadSettings()
	fn(&s)
	p := SettingsPath()
	if p == "" {
		return errors.New("no config directory")
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, append(data, '\n'), 0o644)
}
