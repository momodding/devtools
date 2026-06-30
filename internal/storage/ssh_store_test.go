package storage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"devtools-wails/internal/model"
)

func TestSshConfigJSONBackwardCompatibility(t *testing.T) {
	legacy := `[{"id":"1","name":"prod","host":"example.com","user":"alice","port":22,"identityFile":"","extraArgs":"","terminal":"TERMINAL_APP"}]`
	var cfg []model.SshConfig
	if err := json.Unmarshal([]byte(legacy), &cfg); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if len(cfg) != 1 {
		t.Fatalf("unexpected config count: %d", len(cfg))
	}
	if cfg[0].Password != "" || cfg[0].IdentityPassphrase != "" {
		t.Fatalf("expected new fields to default empty, got: %+v", cfg[0])
	}
}

func TestSaveLoadSshConfigsUseLocalDevtoolsFiles(t *testing.T) {
	dir := t.TempDir()
	prev := sshStorageDirFunc
	sshStorageDirFunc = func() string { return dir }
	t.Cleanup(func() { sshStorageDirFunc = prev })

	want := model.SshConfig{
		ID:                 "bastion",
		Name:               "bastion",
		Host:               "bastion.paas.dana.id",
		User:               "utsman.fajar",
		Port:               22,
		Password:           "pw",
		IdentityFile:       "/tmp/id_rsa",
		IdentityPassphrase: "phrase",
		ExtraArgs:          "",
		Terminal:           model.TerminalApp,
	}
	if err := SaveSshConfigs([]model.SshConfig{want}); err != nil {
		t.Fatalf("save failed: %v", err)
	}

	got := LoadSshConfigs()
	if len(got) != 1 {
		t.Fatalf("unexpected config count: %d", len(got))
	}
	if got[0] != want {
		t.Fatalf("unexpected config: %+v", got[0])
	}

	configBlob, err := os.ReadFile(filepath.Join(dir, "ssh_configs.json"))
	if err != nil {
		t.Fatalf("read configs failed: %v", err)
	}
	if strings.Contains(string(configBlob), "pw") || strings.Contains(string(configBlob), "phrase") {
		t.Fatalf("config file contains secrets: %s", string(configBlob))
	}

	credentialsBlob, err := os.ReadFile(filepath.Join(dir, "ssh_credentials.json"))
	if err != nil {
		t.Fatalf("read credentials failed: %v", err)
	}
	if !strings.Contains(string(credentialsBlob), "pw") || !strings.Contains(string(credentialsBlob), "phrase") {
		t.Fatalf("credentials file missing secrets: %s", string(credentialsBlob))
	}

	dirInfo, err := os.Stat(dir)
	if err != nil {
		t.Fatalf("stat dir failed: %v", err)
	}
	if dirInfo.Mode().Perm() != 0o700 {
		t.Fatalf("unexpected dir mode: %o", dirInfo.Mode().Perm())
	}

	configInfo, err := os.Stat(filepath.Join(dir, "ssh_configs.json"))
	if err != nil {
		t.Fatalf("stat configs failed: %v", err)
	}
	if configInfo.Mode().Perm() != 0o600 {
		t.Fatalf("unexpected configs mode: %o", configInfo.Mode().Perm())
	}

	credentialsInfo, err := os.Stat(filepath.Join(dir, "ssh_credentials.json"))
	if err != nil {
		t.Fatalf("stat credentials failed: %v", err)
	}
	if credentialsInfo.Mode().Perm() != 0o600 {
		t.Fatalf("unexpected credentials mode: %o", credentialsInfo.Mode().Perm())
	}
}

func TestLoadSshConfigsMissingCredentialsKeepsConfig(t *testing.T) {
	dir := t.TempDir()
	prev := sshStorageDirFunc
	sshStorageDirFunc = func() string { return dir }
	t.Cleanup(func() { sshStorageDirFunc = prev })

	blob, err := json.Marshal([]sshConfigRecord{{
		ID:           "bastion",
		Name:         "bastion",
		Host:         "bastion.paas.dana.id",
		User:         "utsman.fajar",
		Port:         22,
		IdentityFile: "/tmp/id_rsa",
		ExtraArgs:    "",
		Terminal:     model.TerminalApp,
	}})
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ssh_configs.json"), blob, 0o600); err != nil {
		t.Fatalf("write configs failed: %v", err)
	}

	got := LoadSshConfigs()
	if len(got) != 1 {
		t.Fatalf("unexpected config count: %d", len(got))
	}
	if got[0].ID != "bastion" || got[0].Host != "bastion.paas.dana.id" || got[0].User != "utsman.fajar" {
		t.Fatalf("unexpected config: %+v", got[0])
	}
	if got[0].Password != "" || got[0].IdentityPassphrase != "" {
		t.Fatalf("expected missing credentials to stay blank, got: %+v", got[0])
	}
}
