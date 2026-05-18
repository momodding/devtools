package storage

import (
	"encoding/json"
	"os"
	"path/filepath"

	"devtools-wails/internal/model"
)

func LoadAIProviderConnections() []model.AIProviderConnection {
	_ = ensureDir()
	b, err := os.ReadFile(filepath.Join(AppSupportDir(), "ai_providers.json"))
	if err != nil {
		return nil
	}
	var out []model.AIProviderConnection
	if json.Unmarshal(b, &out) != nil {
		return nil
	}
	return out
}

func SaveAIProviderConnections(v []model.AIProviderConnection) error {
	if err := ensureDir(); err != nil {
		return err
	}
	p := filepath.Join(AppSupportDir(), "ai_providers.json")
	tmp := p + ".tmp"
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err = os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}
