package state

import (
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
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

func TestSignOutAIProviderRemovesSignedOutProviderAndPersists(t *testing.T) {
	origDelete := deleteAIProviderToken
	origLoadConnections := loadAIProviderConnections
	origSaveConnections := saveAIProviderConnections
	t.Cleanup(func() {
		deleteAIProviderToken = origDelete
		loadAIProviderConnections = origLoadConnections
		saveAIProviderConnections = origSaveConnections
	})

	connections := []model.AIProviderConnection{{ID: "conn-1", ProviderID: model.AIProviderCodex, Name: "Codex"}}
	deleteCalls := 0
	deleteAIProviderToken = func(providerID, connectionID string) error {
		deleteCalls++
		if providerID != string(model.AIProviderCodex) || connectionID != "conn-1" {
			t.Fatalf("unexpected delete call: %s %s", providerID, connectionID)
		}
		return nil
	}
	loadAIProviderConnections = func() []model.AIProviderConnection {
		out := make([]model.AIProviderConnection, len(connections))
		copy(out, connections)
		return out
	}
	saveAIProviderConnections = func(v []model.AIProviderConnection) error {
		connections = append([]model.AIProviderConnection(nil), v...)
		return nil
	}

	svc := &Service{oauthFlows: map[string]ai.PKCEFlow{}, aiTokens: map[string]ai.OAuthToken{}, copilotPollSeqByID: map[string]uint64{}}
	svc.state.AIProviders = []model.AIProviderState{{ID: "conn-1", ProviderID: model.AIProviderCodex, Name: "Codex", Status: model.AIProviderSignedOut}}

	if err := svc.SignOutAIProvider("conn-1"); err != nil {
		t.Fatal(err)
	}
	if deleteCalls != 1 {
		t.Fatalf("expected one token delete call, got %d", deleteCalls)
	}
	if len(svc.state.AIProviders) != 0 {
		t.Fatalf("expected provider removed from state, got %+v", svc.state.AIProviders)
	}
	if len(connections) != 0 {
		t.Fatalf("expected persisted connections removed, got %+v", connections)
	}
}

func TestSignOutAIProviderRemovesErrorProviderAndPersists(t *testing.T) {
	origDelete := deleteAIProviderToken
	origLoadConnections := loadAIProviderConnections
	origSaveConnections := saveAIProviderConnections
	t.Cleanup(func() {
		deleteAIProviderToken = origDelete
		loadAIProviderConnections = origLoadConnections
		saveAIProviderConnections = origSaveConnections
	})

	connections := []model.AIProviderConnection{{ID: "conn-err", ProviderID: model.AIProviderClaude, Name: "Claude"}}
	deleteAIProviderToken = func(providerID, connectionID string) error {
		if providerID != string(model.AIProviderClaude) || connectionID != "conn-err" {
			t.Fatalf("unexpected delete call: %s %s", providerID, connectionID)
		}
		return nil
	}
	loadAIProviderConnections = func() []model.AIProviderConnection {
		out := make([]model.AIProviderConnection, len(connections))
		copy(out, connections)
		return out
	}
	saveAIProviderConnections = func(v []model.AIProviderConnection) error {
		connections = append([]model.AIProviderConnection(nil), v...)
		return nil
	}

	svc := &Service{oauthFlows: map[string]ai.PKCEFlow{}, aiTokens: map[string]ai.OAuthToken{}, copilotPollSeqByID: map[string]uint64{}}
	svc.state.AIProviders = []model.AIProviderState{{
		ID:         "conn-err",
		ProviderID: model.AIProviderClaude,
		Name:       "Claude",
		Status:     model.AIProviderError,
		Error:      "oauth refresh failed",
		Plan:       "pro",
		Windows:    []model.AIQuotaWindow{{Key: "k"}},
	}}

	if err := svc.SignOutAIProvider("conn-err"); err != nil {
		t.Fatal(err)
	}
	if len(svc.state.AIProviders) != 0 {
		t.Fatalf("expected provider removed from state, got %+v", svc.state.AIProviders)
	}
	if len(connections) != 0 {
		t.Fatalf("expected persisted connections removed, got %+v", connections)
	}
}

func TestSignOutAIProviderRemovesReadyProviderAndDeletesToken(t *testing.T) {
	origDelete := deleteAIProviderToken
	origLoadConnections := loadAIProviderConnections
	origSaveConnections := saveAIProviderConnections
	t.Cleanup(func() {
		deleteAIProviderToken = origDelete
		loadAIProviderConnections = origLoadConnections
		saveAIProviderConnections = origSaveConnections
	})

	connections := []model.AIProviderConnection{{ID: "conn-ready", ProviderID: model.AIProviderCopilot, Name: "GitHub Copilot"}}
	deleteCalls := 0
	deleteAIProviderToken = func(providerID, connectionID string) error {
		deleteCalls++
		if providerID != string(model.AIProviderCopilot) || connectionID != "conn-ready" {
			t.Fatalf("unexpected delete call: %s %s", providerID, connectionID)
		}
		return nil
	}
	loadAIProviderConnections = func() []model.AIProviderConnection {
		out := make([]model.AIProviderConnection, len(connections))
		copy(out, connections)
		return out
	}
	saveAIProviderConnections = func(v []model.AIProviderConnection) error {
		connections = append([]model.AIProviderConnection(nil), v...)
		return nil
	}

	svc := &Service{oauthFlows: map[string]ai.PKCEFlow{"conn-ready": {State: "s"}}, aiTokens: map[string]ai.OAuthToken{"conn-ready": {AccessToken: "tok"}}, copilotPollSeqByID: map[string]uint64{"conn-ready": 2}}
	svc.state.AIProviders = []model.AIProviderState{{ID: "conn-ready", ProviderID: model.AIProviderCopilot, Name: "GitHub Copilot", Status: model.AIProviderReady}}

	if err := svc.SignOutAIProvider("conn-ready"); err != nil {
		t.Fatal(err)
	}
	if deleteCalls != 1 {
		t.Fatalf("expected one token delete call, got %d", deleteCalls)
	}
	if len(svc.state.AIProviders) != 0 || len(connections) != 0 {
		t.Fatalf("expected complete removal, state=%+v connections=%+v", svc.state.AIProviders, connections)
	}
	if _, ok := svc.aiTokens["conn-ready"]; ok {
		t.Fatal("expected in-memory token removed")
	}
	if _, ok := svc.oauthFlows["conn-ready"]; ok {
		t.Fatal("expected oauth flow removed")
	}
}

func TestRefreshCodexAndClaudeInvalidRefreshClearsCredentialsAndSignsOut(t *testing.T) {
	origDelete := deleteAIProviderToken
	origCodexCfg := ai.CodexConfig
	origClaudeCfg := ai.ClaudeConfig
	t.Cleanup(func() {
		deleteAIProviderToken = origDelete
		ai.CodexConfig = origCodexCfg
		ai.ClaudeConfig = origClaudeCfg
	})

	deleteCalls := map[string]int{}
	deleteAIProviderToken = func(providerID, connectionID string) error {
		deleteCalls[providerID+":"+connectionID]++
		return nil
	}

	refresh401 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
	}))
	defer refresh401.Close()

	ai.CodexConfig.TokenURL = refresh401.URL
	ai.ClaudeConfig.TokenURL = refresh401.URL

	svc := &Service{oauthFlows: map[string]ai.PKCEFlow{"codex-1": {State: "x"}, "claude-1": {State: "y"}}, aiTokens: map[string]ai.OAuthToken{"codex-1": {AccessToken: "tok", RefreshToken: "r1"}, "claude-1": {AccessToken: "tok", RefreshToken: "r2"}}, copilotPollSeqByID: map[string]uint64{}}
	svc.state.AIProviders = []model.AIProviderState{
		{ID: "codex-1", ProviderID: model.AIProviderCodex, Name: "Codex", Status: model.AIProviderFetching, Plan: "pro", Windows: []model.AIQuotaWindow{{Key: "k"}}, FetchedAtMS: 12345, Error: "bad"},
		{ID: "claude-1", ProviderID: model.AIProviderClaude, Name: "Claude", Status: model.AIProviderFetching, Plan: "max", Windows: []model.AIQuotaWindow{{Key: "k2"}}, FetchedAtMS: 45678, Error: "bad"},
	}

	svc.refreshCodexWithToken("codex-1", ai.OAuthToken{AccessToken: "tok", RefreshToken: "r1"})
	svc.refreshClaudeWithToken("claude-1", ai.OAuthToken{AccessToken: "tok", RefreshToken: "r2"})

	codex := svc.providerByConnectionID("codex-1")
	claude := svc.providerByConnectionID("claude-1")
	if codex.Status != model.AIProviderSignedOut || codex.Plan != "" || len(codex.Windows) != 0 || codex.FetchedAtMS != 0 || codex.Error != "" || codex.LoginFlow != nil {
		t.Fatalf("expected codex reset to signed out, got %+v", codex)
	}
	if claude.Status != model.AIProviderSignedOut || claude.Plan != "" || len(claude.Windows) != 0 || claude.FetchedAtMS != 0 || claude.Error != "" || claude.LoginFlow != nil {
		t.Fatalf("expected claude reset to signed out, got %+v", claude)
	}
	if _, ok := svc.aiTokens["codex-1"]; ok {
		t.Fatal("expected codex token removed")
	}
	if _, ok := svc.aiTokens["claude-1"]; ok {
		t.Fatal("expected claude token removed")
	}
	if _, ok := svc.oauthFlows["codex-1"]; ok {
		t.Fatal("expected codex oauth flow removed")
	}
	if _, ok := svc.oauthFlows["claude-1"]; ok {
		t.Fatal("expected claude oauth flow removed")
	}
	if deleteCalls[string(model.AIProviderCodex)+":codex-1"] != 1 || deleteCalls[string(model.AIProviderClaude)+":claude-1"] != 1 {
		t.Fatalf("expected delete token for codex+claude once each, got %+v", deleteCalls)
	}
}

func TestRefreshCodexAndClaudeInvalidUsageClearsCredentialsAndSignsOut(t *testing.T) {
	origDelete := deleteAIProviderToken
	origCodexUsageURL := ai.CodexUsageURL
	origClaudeUsageURL := ai.ClaudeUsageURL
	t.Cleanup(func() {
		deleteAIProviderToken = origDelete
		ai.CodexUsageURL = origCodexUsageURL
		ai.ClaudeUsageURL = origClaudeUsageURL
	})

	deleteCalls := map[string]int{}
	deleteAIProviderToken = func(providerID, connectionID string) error {
		deleteCalls[providerID+":"+connectionID]++
		return nil
	}

	usageErr := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":"forbidden"}`))
	}))
	defer usageErr.Close()

	ai.CodexUsageURL = usageErr.URL
	ai.ClaudeUsageURL = usageErr.URL

	svc := &Service{oauthFlows: map[string]ai.PKCEFlow{"codex-u": {State: "x"}, "claude-u": {State: "y"}}, aiTokens: map[string]ai.OAuthToken{"codex-u": {AccessToken: "tok"}, "claude-u": {AccessToken: "tok"}}, copilotPollSeqByID: map[string]uint64{}}
	svc.state.AIProviders = []model.AIProviderState{
		{ID: "codex-u", ProviderID: model.AIProviderCodex, Name: "Codex", Status: model.AIProviderFetching, Plan: "pro", Windows: []model.AIQuotaWindow{{Key: "k"}}, FetchedAtMS: 12345, Error: "bad"},
		{ID: "claude-u", ProviderID: model.AIProviderClaude, Name: "Claude", Status: model.AIProviderFetching, Plan: "max", Windows: []model.AIQuotaWindow{{Key: "k2"}}, FetchedAtMS: 45678, Error: "bad"},
	}

	svc.refreshCodexWithToken("codex-u", ai.OAuthToken{AccessToken: "tok"})
	svc.refreshClaudeWithToken("claude-u", ai.OAuthToken{AccessToken: "tok"})

	codex := svc.providerByConnectionID("codex-u")
	claude := svc.providerByConnectionID("claude-u")
	if codex.Status != model.AIProviderSignedOut || codex.Plan != "" || len(codex.Windows) != 0 || codex.FetchedAtMS != 0 || codex.Error != "" || codex.LoginFlow != nil {
		t.Fatalf("expected codex reset to signed out, got %+v", codex)
	}
	if claude.Status != model.AIProviderSignedOut || claude.Plan != "" || len(claude.Windows) != 0 || claude.FetchedAtMS != 0 || claude.Error != "" || claude.LoginFlow != nil {
		t.Fatalf("expected claude reset to signed out, got %+v", claude)
	}
	if _, ok := svc.aiTokens["codex-u"]; ok {
		t.Fatal("expected codex token removed")
	}
	if _, ok := svc.aiTokens["claude-u"]; ok {
		t.Fatal("expected claude token removed")
	}
	if _, ok := svc.oauthFlows["codex-u"]; ok {
		t.Fatal("expected codex oauth flow removed")
	}
	if _, ok := svc.oauthFlows["claude-u"]; ok {
		t.Fatal("expected claude oauth flow removed")
	}
	if deleteCalls[string(model.AIProviderCodex)+":codex-u"] != 1 || deleteCalls[string(model.AIProviderClaude)+":claude-u"] != 1 {
		t.Fatalf("expected delete token for codex+claude once each, got %+v", deleteCalls)
	}
}

func TestSignOutAIProviderFailureDoesNotMutateInMemoryState(t *testing.T) {
	origDelete := deleteAIProviderToken
	origLoadConnections := loadAIProviderConnections
	origSaveConnections := saveAIProviderConnections
	t.Cleanup(func() {
		deleteAIProviderToken = origDelete
		loadAIProviderConnections = origLoadConnections
		saveAIProviderConnections = origSaveConnections
	})

	t.Run("token delete failure", func(t *testing.T) {
		connections := []model.AIProviderConnection{{ID: "conn-del", ProviderID: model.AIProviderCodex, Name: "Codex"}}
		deleteAIProviderToken = func(providerID, connectionID string) error {
			return errors.New("keychain delete failed")
		}
		loadAIProviderConnections = func() []model.AIProviderConnection {
			out := make([]model.AIProviderConnection, len(connections))
			copy(out, connections)
			return out
		}
		saveAIProviderConnections = func(v []model.AIProviderConnection) error {
			connections = append([]model.AIProviderConnection(nil), v...)
			return nil
		}

		svc := &Service{oauthFlows: map[string]ai.PKCEFlow{"conn-del": {State: "s"}}, aiTokens: map[string]ai.OAuthToken{"conn-del": {AccessToken: "tok"}}, copilotPollSeqByID: map[string]uint64{}}
		svc.state.AIProviders = []model.AIProviderState{{ID: "conn-del", ProviderID: model.AIProviderCodex, Name: "Codex", Status: model.AIProviderError}}

		err := svc.SignOutAIProvider("conn-del")
		if err == nil {
			t.Fatal("expected error")
		}
		if len(svc.state.AIProviders) != 1 || svc.state.AIProviders[0].ID != "conn-del" {
			t.Fatalf("provider should remain in memory on delete failure: %+v", svc.state.AIProviders)
		}
		if _, ok := svc.aiTokens["conn-del"]; !ok {
			t.Fatal("token should remain in memory on delete failure")
		}
		if _, ok := svc.oauthFlows["conn-del"]; !ok {
			t.Fatal("oauth flow should remain in memory on delete failure")
		}
		if len(connections) != 1 || connections[0].ID != "conn-del" {
			t.Fatalf("connections should remain unchanged on delete failure: %+v", connections)
		}
	})

	t.Run("connections save failure", func(t *testing.T) {
		connections := []model.AIProviderConnection{{ID: "conn-save", ProviderID: model.AIProviderClaude, Name: "Claude"}}
		deleteAIProviderToken = func(providerID, connectionID string) error {
			return nil
		}
		loadAIProviderConnections = func() []model.AIProviderConnection {
			out := make([]model.AIProviderConnection, len(connections))
			copy(out, connections)
			return out
		}
		saveAIProviderConnections = func(v []model.AIProviderConnection) error {
			return errors.New("save failed")
		}

		svc := &Service{oauthFlows: map[string]ai.PKCEFlow{"conn-save": {State: "s"}}, aiTokens: map[string]ai.OAuthToken{"conn-save": {AccessToken: "tok"}}, copilotPollSeqByID: map[string]uint64{}}
		svc.state.AIProviders = []model.AIProviderState{{ID: "conn-save", ProviderID: model.AIProviderClaude, Name: "Claude", Status: model.AIProviderError}}

		err := svc.SignOutAIProvider("conn-save")
		if err == nil {
			t.Fatal("expected error")
		}
		if len(svc.state.AIProviders) != 1 || svc.state.AIProviders[0].ID != "conn-save" {
			t.Fatalf("provider should remain in memory on save failure: %+v", svc.state.AIProviders)
		}
		if _, ok := svc.aiTokens["conn-save"]; !ok {
			t.Fatal("token should remain in memory on save failure")
		}
		if _, ok := svc.oauthFlows["conn-save"]; !ok {
			t.Fatal("oauth flow should remain in memory on save failure")
		}
		if len(connections) != 1 || connections[0].ID != "conn-save" {
			t.Fatalf("connections should remain unchanged on save failure: %+v", connections)
		}
	})
}

func TestComputeRefreshesScreenCapturePermission(t *testing.T) {
	original := screenCapturePermissionGranted
	t.Cleanup(func() { screenCapturePermissionGranted = original })

	svc := &Service{}

	screenCapturePermissionGranted = func() bool { return false }
	svc.compute()
	if svc.Snapshot().ScreenCapturePermissionGranted {
		t.Fatal("expected screen capture permission to be false")
	}

	screenCapturePermissionGranted = func() bool { return true }
	svc.compute()
	if !svc.Snapshot().ScreenCapturePermissionGranted {
		t.Fatal("expected screen capture permission to be true")
	}
}
