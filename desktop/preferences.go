package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
)

type filePreferences struct {
	path     string
	username string
	theme    string
}

type preferenceData struct {
	Username string `json:"rememberedUsername,omitempty"`
	Theme    string `json:"theme,omitempty"`
}

func loadPreferences() *filePreferences {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return &filePreferences{}
	}
	p := &filePreferences{path: filepath.Join(dir, "login-preferences.json")}
	data, err := os.ReadFile(p.path)
	if err == nil {
		var saved preferenceData
		if json.Unmarshal(data, &saved) == nil {
			p.username = strings.TrimSpace(saved.Username)
			p.theme = normalizeTheme(saved.Theme)
		}
	}
	return p
}

func (p *filePreferences) RememberedUsername() string { return p.username }

func (p *filePreferences) SetRememberedUsername(username string) error {
	p.username = strings.TrimSpace(username)
	return p.save()
}

func (p *filePreferences) ThemeMode() string { return normalizeTheme(p.theme) }

func (p *filePreferences) SetThemeMode(mode string) error {
	p.theme = normalizeTheme(mode)
	return p.save()
}

func (p *filePreferences) save() error {
	if p.path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(p.path), 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(preferenceData{Username: p.username, Theme: normalizeTheme(p.theme)})
	if err != nil {
		return err
	}
	return os.WriteFile(p.path, data, 0o600)
}
