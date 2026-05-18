package storage

import (
	"encoding/json"
	"os"
	"path/filepath"

	"devtools-wails/internal/model"
)

func LoadAccounts() []model.TotpAccount {
	_ = ensureDir()
	b, err := os.ReadFile(filepath.Join(AppSupportDir(), "accounts.json"))
	if err != nil {
		return nil
	}
	var out []model.TotpAccount
	if json.Unmarshal(b, &out) != nil {
		return nil
	}
	return out
}

func SaveAccounts(v []model.TotpAccount) error {
	if err := ensureDir(); err != nil {
		return err
	}
	p := filepath.Join(AppSupportDir(), "accounts.json")
	tmp := p + ".tmp"
	b, _ := json.MarshalIndent(v, "", "  ")
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}
