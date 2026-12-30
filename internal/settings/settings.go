// Package settings keeps the choices of the user between sessions.
package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// Theme is a choice of colours.
type Theme string

// The themes. System follows the colour mode of the system.
const (
	System Theme = "system"
	Mocha  Theme = "mocha"
	Latte  Theme = "latte"
)

// File is a configuration that the person opened.
type File struct {
	Path   string    `json:"path"` // Absolute.
	Model  string    `json:"model"`
	Opened time.Time `json:"opened"`
}

// Copy is a file with the last configuration that Prontosaurus read from a
// Classic remote or wrote to one, with what the remote then reported.
type Copy struct {
	Path string `json:"path"` // Absolute.
	Sum  string `json:"sha256"`
	Size int    `json:"size"`
	Date string `json:"date"`
	Time string `json:"time"`
}

const maxRecent = 5

// Settings holds every choice in the file.
type Settings struct {
	Theme  Theme             `json:"theme"`
	Recent []File            `json:"recent,omitempty"` // The last one first.
	Models map[string]string `json:"models,omitempty"` // The chosen model of each file, by its absolute path.
	Copies map[uint32]Copy   `json:"copies,omitempty"` // By the capability code of the remote.
}

// Remember puts a file first, without a second entry for its path.
func (s *Settings) Remember(f File) {
	s.Forget(f.Path)
	s.Recent = slices.Insert(s.Recent, 0, f)
	s.Recent = s.Recent[:min(len(s.Recent), maxRecent)]
}

// Forget removes the entry of a path.
func (s *Settings) Forget(path string) {
	s.Recent = slices.DeleteFunc(s.Recent, func(f File) bool { return f.Path == path })
}

// SetModel keeps the model of a file, or removes it with an empty name.
func (s *Settings) SetModel(path, model string) {
	if model == "" {
		delete(s.Models, path)
		return
	}
	if s.Models == nil {
		s.Models = map[string]string{}
	}
	s.Models[path] = model
}

// SetCopy keeps the copy of the remotes with this capability code.
func (s *Settings) SetCopy(code uint32, c Copy) {
	if s.Copies == nil {
		s.Copies = map[uint32]Copy{}
	}
	s.Copies[code] = c
}

// Path returns the settings file in the configuration folder of the user.
func Path() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "prontosaurus", "settings.json"), nil
}

// Load never fails. A missing file, a damaged file or an empty path gives the
// defaults. An unknown theme gives the default theme.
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
	default:
		s.Theme = System
	}
	s.Recent = slices.DeleteFunc(s.Recent, func(f File) bool { return !filepath.IsAbs(f.Path) })
	s.Recent = s.Recent[:min(len(s.Recent), maxRecent)]
	return s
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
