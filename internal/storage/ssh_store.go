package storage

import (
	"encoding/json"
	"os"
	"path/filepath"

	"devtools-wails/internal/model"
)

var sshStorageDirFunc = defaultSshStorageDir

type sshConfigRecord struct {
	ID           string         `json:"id"`
	Name         string         `json:"name"`
	Host         string         `json:"host"`
	User         string         `json:"user"`
	Port         int            `json:"port"`
	IdentityFile string         `json:"identityFile"`
	ExtraArgs    string         `json:"extraArgs"`
	Terminal     model.Terminal `json:"terminal"`
}

type sshCredentialsRecord struct {
	Password           string `json:"password"`
	IdentityPassphrase string `json:"identityPassphrase"`
}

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

func defaultSshStorageDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "devtools")
}

func ensureSshStorageDir() error {
	if err := os.MkdirAll(sshStorageDirFunc(), 0o700); err != nil {
		return err
	}
	return os.Chmod(sshStorageDirFunc(), 0o700)
}

func sshConfigPath() string {
	return filepath.Join(sshStorageDirFunc(), "ssh_configs.json")
}

func sshCredentialsPath() string {
	return filepath.Join(sshStorageDirFunc(), "ssh_credentials.json")
}

func legacyAppSupportDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "Application Support", "DevTools")
}

func legacySshConfigPath() string {
	return filepath.Join(legacyAppSupportDir(), "ssh.json.enc")
}

func loadLegacyEncryptedSshConfigs() []model.SshConfig {
	blob, err := os.ReadFile(legacySshConfigPath())
	if err != nil {
		return nil
	}
	key, err := keychainLoad(aesService, aesAccount)
	if err != nil || len(key) != 32 {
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

func LoadSshConfigs() []model.SshConfig {
	blob, err := os.ReadFile(sshConfigPath())
	if err != nil {
		if !os.IsNotExist(err) {
			return nil
		}
		legacy := loadLegacyEncryptedSshConfigs()
		if len(legacy) == 0 {
			return nil
		}
		_ = SaveSshConfigs(legacy)
		return legacy
	}

	var records []sshConfigRecord
	if json.Unmarshal(blob, &records) != nil {
		return nil
	}

	credentials := map[string]sshCredentialsRecord{}
	credsBlob, err := os.ReadFile(sshCredentialsPath())
	if err == nil {
		if json.Unmarshal(credsBlob, &credentials) != nil {
			credentials = map[string]sshCredentialsRecord{}
		}
	}

	out := make([]model.SshConfig, 0, len(records))
	for _, record := range records {
		cfg := model.SshConfig{
			ID:           record.ID,
			Name:         record.Name,
			Host:         record.Host,
			User:         record.User,
			Port:         record.Port,
			IdentityFile: record.IdentityFile,
			ExtraArgs:    record.ExtraArgs,
			Terminal:     record.Terminal,
		}
		if secret, ok := credentials[record.ID]; ok {
			cfg.Password = secret.Password
			cfg.IdentityPassphrase = secret.IdentityPassphrase
		}
		out = append(out, cfg)
	}
	return out
}

func SaveSshConfigs(cfg []model.SshConfig) error {
	if err := ensureSshStorageDir(); err != nil {
		return err
	}

	configs := make([]sshConfigRecord, 0, len(cfg))
	credentials := make(map[string]sshCredentialsRecord, len(cfg))
	for _, item := range cfg {
		configs = append(configs, sshConfigRecord{
			ID:           item.ID,
			Name:         item.Name,
			Host:         item.Host,
			User:         item.User,
			Port:         item.Port,
			IdentityFile: item.IdentityFile,
			ExtraArgs:    item.ExtraArgs,
			Terminal:     item.Terminal,
		})
		credentials[item.ID] = sshCredentialsRecord{
			Password:           item.Password,
			IdentityPassphrase: item.IdentityPassphrase,
		}
	}

	configBlob, err := json.Marshal(configs)
	if err != nil {
		return err
	}
	credentialsBlob, err := json.Marshal(credentials)
	if err != nil {
		return err
	}

	configPath := sshConfigPath()
	configTmp := configPath + ".tmp"
	if err := os.WriteFile(configTmp, configBlob, 0o600); err != nil {
		return err
	}

	credentialsPath := sshCredentialsPath()
	credentialsTmp := credentialsPath + ".tmp"
	if err := os.WriteFile(credentialsTmp, credentialsBlob, 0o600); err != nil {
		return err
	}
	if err := os.Rename(credentialsTmp, credentialsPath); err != nil {
		return err
	}
	if err := os.Rename(configTmp, configPath); err != nil {
		return err
	}
	return nil
}
