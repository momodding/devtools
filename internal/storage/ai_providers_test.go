package storage

import (
	"os"
	"path/filepath"
	"testing"

	"devtools-wails/internal/model"
)

func TestSaveLoadAIProviderConnections(t *testing.T) {
	dir := t.TempDir()
	orig := appSupportDirFunc
	appSupportDirFunc = func() string { return dir }
	t.Cleanup(func() { appSupportDirFunc = orig })

	in := []model.AIProviderConnection{{ID: "a", ProviderID: model.AIProviderCodex, Name: "Codex", CreatedAt: 1}}
	if err := SaveAIProviderConnections(in); err != nil {
		t.Fatal(err)
	}
	out := LoadAIProviderConnections()
	if len(out) != 1 || out[0].ID != "a" || out[0].ProviderID != model.AIProviderCodex {
		t.Fatalf("unexpected loaded connections: %+v", out)
	}
	if _, err := os.Stat(filepath.Join(dir, "ai_providers.json")); err != nil {
		t.Fatalf("expected storage file: %v", err)
	}
}
