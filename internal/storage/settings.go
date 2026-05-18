package storage

import (
	"encoding/json"
	"os"
	"path/filepath"

	"devtools-wails/internal/model"
)

func LoadSettings() model.AppSettings {
	_ = ensureDir()
	p := filepath.Join(AppSupportDir(), "settings.json")
	b, err := os.ReadFile(p)
	if err != nil {
		return model.AppSettings{CloseAction: model.HideToMenubar}
	}
	var s model.AppSettings
	if json.Unmarshal(b, &s) != nil {
		return model.AppSettings{CloseAction: model.HideToMenubar}
	}
	if s.CloseAction == "" {
		s.CloseAction = model.HideToMenubar
	}
	return s
}

func SaveSettings(s model.AppSettings) error {
	if err := ensureDir(); err != nil {
		return err
	}
	p := filepath.Join(AppSupportDir(), "settings.json")
	tmp := p + ".tmp"
	b, _ := json.MarshalIndent(s, "", "  ")
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}
