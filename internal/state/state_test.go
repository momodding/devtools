package state

import (
	"encoding/base64"
	"errors"
	"testing"

	"devtools-wails/internal/ai"
	"devtools-wails/internal/model"
)

func TestParseDataURLBase64(t *testing.T) {
	raw := []byte("hello")
	enc := base64.StdEncoding.EncodeToString(raw)
	got, err := parseDataURLBase64("data:image/png;base64," + enc)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "hello" {
		t.Fatalf("unexpected %q", string(got))
	}
}

func TestDetectSshRuntimeStatus(t *testing.T) {
	original := lookupPath
	t.Cleanup(func() { lookupPath = original })
	lookupPath = func(name string) (string, error) {
		switch name {
		case "ssh":
			return "/usr/bin/ssh", nil
		case "expect":
			return "", errors.New("missing")
		default:
			return "", errors.New("missing")
		}
	}
	status := detectSshRuntimeStatus()
	if status.Ready || len(status.Missing) != 1 || status.Missing[0] != "expect" {
		t.Fatalf("unexpected status: %+v", status)
	}
}

func TestSupportedProvidersIncludesCopilot(t *testing.T) {
	providers := supportedAIProviders()
	seen := map[model.AIProviderID]bool{}
	for _, p := range providers {
		seen[p.ID] = true
	}
	if !seen[model.AIProviderCopilot] || !seen[model.AIProviderCodex] || !seen[model.AIProviderClaude] {
		t.Fatalf("missing providers: %#v", seen)
	}
}

func TestAddAIProviderAllowsMultipleCopilot(t *testing.T) {
	svc := &Service{oauthFlows: map[string]ai.PKCEFlow{}, aiTokens: map[string]ai.OAuthToken{}, copilotPollSeqByID: map[string]uint64{}}
	first, err := svc.AddAIProvider("copilot")
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.AddAIProvider("copilot")
	if err != nil {
		t.Fatal(err)
	}
	if first.ID == second.ID || first.ProviderID != model.AIProviderCopilot || second.ProviderID != model.AIProviderCopilot {
		t.Fatalf("unexpected providers: %#v %#v", first, second)
	}
}

func TestCompleteAIProviderLoginRejectsStateMismatch(t *testing.T) {
	svc := &Service{oauthFlows: map[string]ai.PKCEFlow{"conn-codex": {State: "expected", Verifier: "v"}}, aiTokens: map[string]ai.OAuthToken{}, copilotPollSeqByID: map[string]uint64{}}
	svc.state.AIProviders = []model.AIProviderState{{ID: "conn-codex", ProviderID: model.AIProviderCodex, Name: "Codex"}}
	err := svc.CompleteAIProviderLogin("conn-codex", "https://example/callback?code=abc&state=wrong")
	if err == nil || err.Error() != "oauth state mismatch" {
		t.Fatalf("expected oauth state mismatch, got %v", err)
	}
}

func TestStartAIProviderLoginKeepsFlowPerConnection(t *testing.T) {
	svc := &Service{oauthFlows: map[string]ai.PKCEFlow{}, aiTokens: map[string]ai.OAuthToken{}, copilotPollSeqByID: map[string]uint64{}}
	svc.state.AIProviders = []model.AIProviderState{{ID: "codex-1", ProviderID: model.AIProviderCodex, Name: "Codex"}, {ID: "codex-2", ProviderID: model.AIProviderCodex, Name: "Codex 2"}}
	if _, err := svc.StartAIProviderLogin("codex-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.StartAIProviderLogin("codex-2"); err != nil {
		t.Fatal(err)
	}
	if len(svc.oauthFlows) != 2 || svc.oauthFlows["codex-1"].State == svc.oauthFlows["codex-2"].State {
		t.Fatalf("bad oauth flows: %#v", svc.oauthFlows)
	}
}
