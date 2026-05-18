package storage

import (
	"encoding/json"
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
