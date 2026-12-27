// Package settings keeps the choices of the user between sessions.
package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Theme is a choice of colours.
type Theme string

// The themes. System follows the colour mode of the system.
const (
	System Theme = "system"
	Mocha  Theme = "mocha"
	Latte  Theme = "latte"
)

// Settings holds every choice in the file.
type Settings struct {
	Theme Theme `json:"theme"`
}

// Path returns the settings file in the configuration folder of the user.
func Path() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "prontosaurus", "settings.json"), nil
}

// Load never fails. A missing file, a damaged file, an empty path or an
// unknown theme gives the defaults.
func Load(path string) Settings {
	defaults := Settings{Theme: System}
	data, err := os.ReadFile(path)
	if err != nil {
		return defaults
	}
	var s Settings
	if json.Unmarshal(data, &s) != nil {
		return defaults
	}
	switch s.Theme {
	case System, Mocha, Latte:
		return s
	}
	return defaults
}

// Save writes the file and makes its folder.
func Save(path string, s Settings) error {
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}
