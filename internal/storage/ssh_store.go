package storage

import (
	"encoding/json"
	"os"
	"path/filepath"

	"devtools-wails/internal/model"
)

func loadOrCreateAESKey() ([]byte, error) {
	if b, err := keychainLoad(aesService, aesAccount); err == nil && len(b) == 32 {
		return b, nil
	}
	k, err := GenerateAESKey()
	if err != nil {
		return nil, err
	}
	return k, keychainSave(aesService, aesAccount, k)
}

func LoadSshConfigs() []model.SshConfig {
	_ = ensureDir()
	p := filepath.Join(AppSupportDir(), "ssh.json.enc")
	blob, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	key, err := loadOrCreateAESKey()
	if err != nil {
		return nil
	}
	plain, err := DecryptAESGCM(key, blob)
	if err != nil {
		return nil
	}
	var out []model.SshConfig
	if json.Unmarshal(plain, &out) != nil {
		return nil
	}
	return out
}

func SaveSshConfigs(cfg []model.SshConfig) error {
	if err := ensureDir(); err != nil {
		return err
	}
	key, err := loadOrCreateAESKey()
	if err != nil {
		return err
	}
	plain, _ := json.Marshal(cfg)
	enc, err := EncryptAESGCM(key, plain)
	if err != nil {
		return err
	}
	p := filepath.Join(AppSupportDir(), "ssh.json.enc")
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, enc, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}
