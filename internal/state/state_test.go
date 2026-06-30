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
	if !seen[model.AIProviderCopilot] || !seen[model.AIProviderCodex] || !seen[model.AIProviderClaude] || !seen[model.AIProviderLiteLLM] {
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
func TestAddAIProviderWithBudgetThresholdPersistsThreshold(t *testing.T) {
	origLoadConnections := loadAIProviderConnections
	origSaveConnections := saveAIProviderConnections
	t.Cleanup(func() {
		loadAIProviderConnections = origLoadConnections
		saveAIProviderConnections = origSaveConnections
	})

	var saved []model.AIProviderConnection
	loadAIProviderConnections = func() []model.AIProviderConnection { return nil }
	saveAIProviderConnections = func(v []model.AIProviderConnection) error {
		saved = append([]model.AIProviderConnection(nil), v...)
		return nil
	}

	svc := &Service{oauthFlows: map[string]ai.PKCEFlow{}, aiTokens: map[string]ai.OAuthToken{}, copilotPollSeqByID: map[string]uint64{}}
	provider, err := svc.AddAIProviderWithBudgetThreshold("codex", 25)
	if err != nil {
		t.Fatal(err)
	}
	if provider.ProviderID != model.AIProviderCodex || provider.BudgetThresholdUSD != 25 {
		t.Fatalf("unexpected provider: %+v", provider)
	}
	if len(saved) != 1 || saved[0].BudgetThresholdUSD != 25 || saved[0].ProviderID != model.AIProviderCodex {
		t.Fatalf("unexpected saved connections: %+v", saved)
	}

	compat, err := svc.AddAIProvider("claude")
	if err != nil {
		t.Fatal(err)
	}
	if compat.BudgetThresholdUSD != 0 {
		t.Fatalf("expected zero threshold for compatibility path, got %+v", compat)
	}
}

func TestSetAIProviderBudgetThresholdPersistsAndUpdatesState(t *testing.T) {
	origLoadConnections := loadAIProviderConnections
	origSaveConnections := saveAIProviderConnections
	t.Cleanup(func() {
		loadAIProviderConnections = origLoadConnections
		saveAIProviderConnections = origSaveConnections
	})

	connections := []model.AIProviderConnection{{ID: "conn-1", ProviderID: model.AIProviderCodex, Name: "Codex", BudgetThresholdUSD: 0}}
	loadAIProviderConnections = func() []model.AIProviderConnection {
		return append([]model.AIProviderConnection(nil), connections...)
	}
	saveAIProviderConnections = func(v []model.AIProviderConnection) error {
		connections = append([]model.AIProviderConnection(nil), v...)
		return nil
	}

	svc := &Service{oauthFlows: map[string]ai.PKCEFlow{}, aiTokens: map[string]ai.OAuthToken{}, copilotPollSeqByID: map[string]uint64{}}
	svc.state.AIProviders = []model.AIProviderState{{ID: "conn-1", ProviderID: model.AIProviderCodex, Name: "Codex", BudgetThresholdUSD: 0}}

	updated, err := svc.SetAIProviderBudgetThreshold("conn-1", 42.5)
	if err != nil {
		t.Fatal(err)
	}
	if updated.BudgetThresholdUSD != 42.5 || svc.state.AIProviders[0].BudgetThresholdUSD != 42.5 || connections[0].BudgetThresholdUSD != 42.5 {
		t.Fatalf("expected threshold 42.5 everywhere, got state=%+v persisted=%+v", svc.state.AIProviders[0], connections)
	}

	cleared, err := svc.SetAIProviderBudgetThreshold("conn-1", 0)
	if err != nil {
		t.Fatal(err)
	}
	if cleared.BudgetThresholdUSD != 0 || svc.state.AIProviders[0].BudgetThresholdUSD != 0 || connections[0].BudgetThresholdUSD != 0 {
		t.Fatalf("expected cleared threshold, got state=%+v persisted=%+v", svc.state.AIProviders[0], connections)
	}

	beforeState := svc.state.AIProviders[0]
	beforePersisted := connections[0]
	got, err := svc.SetAIProviderBudgetThreshold("conn-1", -1)
	if err == nil || err.Error() != "budget threshold must be zero or greater" {
		t.Fatalf("expected validation error, got provider=%+v err=%v", got, err)
	}
	if svc.state.AIProviders[0].BudgetThresholdUSD != beforeState.BudgetThresholdUSD || connections[0].BudgetThresholdUSD != beforePersisted.BudgetThresholdUSD {
		t.Fatalf("state mutated after failed update: state=%+v persisted=%+v", svc.state.AIProviders[0], connections[0])
	}
}

func TestSetLiteLLMBudgetThresholdRecomputesExistingSpendWindow(t *testing.T) {
	origLoadConnections := loadAIProviderConnections
	origSaveConnections := saveAIProviderConnections
	t.Cleanup(func() {
		loadAIProviderConnections = origLoadConnections
		saveAIProviderConnections = origSaveConnections
	})

	connections := []model.AIProviderConnection{{ID: "conn-llm", ProviderID: model.AIProviderLiteLLM, Name: "LiteLLM", BudgetThresholdUSD: 10}}
	loadAIProviderConnections = func() []model.AIProviderConnection {
		return append([]model.AIProviderConnection(nil), connections...)
	}
	saveAIProviderConnections = func(v []model.AIProviderConnection) error {
		connections = append([]model.AIProviderConnection(nil), v...)
		return nil
	}

	svc := &Service{oauthFlows: map[string]ai.PKCEFlow{}, aiTokens: map[string]ai.OAuthToken{}, copilotPollSeqByID: map[string]uint64{}}
	svc.state.AIProviders = []model.AIProviderState{{
		ID:                 "conn-llm",
		ProviderID:         model.AIProviderLiteLLM,
		Name:               "LiteLLM",
		BudgetThresholdUSD: 10,
		Windows: []model.AIQuotaWindow{{
			Key:   "litellm_spend_threshold",
			Unit:  "usd",
			Used:  12.5,
			Total: 10,
		}},
		BudgetAlert: &model.AIBudgetAlert{SpendUSD: 12.5, ThresholdUSD: 10, Message: "old"},
	}}

	updated, err := svc.SetAIProviderBudgetThreshold("conn-llm", 20)
	if err != nil {
		t.Fatal(err)
	}
	window := updated.Windows[0]
	if window.Total != 20 || window.Remaining != 7.5 || window.UsedPercent != 62.5 || window.RemainingPercent != 37.5 || window.Unknown {
		t.Fatalf("unexpected recomputed window: %+v", window)
	}
	if updated.BudgetAlert != nil {
		t.Fatalf("expected alert cleared under higher threshold, got %+v", updated.BudgetAlert)
	}

	updated, err = svc.SetAIProviderBudgetThreshold("conn-llm", 10)
	if err != nil {
		t.Fatal(err)
	}
	if updated.BudgetAlert == nil || updated.BudgetAlert.SpendUSD != 12.5 || updated.BudgetAlert.ThresholdUSD != 10 {
		t.Fatalf("expected alert at threshold, got %+v", updated.BudgetAlert)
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

	codexFacade, ok := newOAuthProviderFacade(model.AIProviderCodex)
	if !ok {
		t.Fatal("expected codex facade")
	}
	claudeFacade, ok := newOAuthProviderFacade(model.AIProviderClaude)
	if !ok {
		t.Fatal("expected claude facade")
	}
	svc.refreshOAuthProviderWithToken("codex-1", ai.OAuthToken{AccessToken: "tok", RefreshToken: "r1"}, codexFacade)
	svc.refreshOAuthProviderWithToken("claude-1", ai.OAuthToken{AccessToken: "tok", RefreshToken: "r2"}, claudeFacade)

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

	codexFacade, ok := newOAuthProviderFacade(model.AIProviderCodex)
	if !ok {
		t.Fatal("expected codex facade")
	}
	claudeFacade, ok := newOAuthProviderFacade(model.AIProviderClaude)
	if !ok {
		t.Fatal("expected claude facade")
	}
	svc.refreshOAuthProviderWithToken("codex-u", ai.OAuthToken{AccessToken: "tok"}, codexFacade)
	svc.refreshOAuthProviderWithToken("claude-u", ai.OAuthToken{AccessToken: "tok"}, claudeFacade)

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
func TestRefreshOAuthProviderWithTokenSavesRotatedTokenOnUsageError(t *testing.T) {
	origSaveToken := saveAIProviderToken
	origCodexCfg := ai.CodexConfig
	origCodexUsageURL := ai.CodexUsageURL
	t.Cleanup(func() {
		saveAIProviderToken = origSaveToken
		ai.CodexConfig = origCodexCfg
		ai.CodexUsageURL = origCodexUsageURL
	})

	var savedProviderID, savedConnectionID string
	var savedToken ai.OAuthToken
	saveAIProviderToken = func(providerID, connectionID string, token ai.OAuthToken) error {
		savedProviderID = providerID
		savedConnectionID = connectionID
		savedToken = token
		return nil
	}

	tokenServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"new-token","refresh_token":"new-refresh"}`))
	}))
	defer tokenServer.Close()
	usageServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":"boom"}`))
	}))
	defer usageServer.Close()

	ai.CodexConfig.TokenURL = tokenServer.URL
	ai.CodexUsageURL = usageServer.URL

	oldToken := ai.OAuthToken{AccessToken: "old-token", RefreshToken: "old-refresh"}
	svc := &Service{oauthFlows: map[string]ai.PKCEFlow{}, aiTokens: map[string]ai.OAuthToken{"conn-rotated": oldToken}, copilotPollSeqByID: map[string]uint64{}}
	svc.state.AIProviders = []model.AIProviderState{{
		ID:          "conn-rotated",
		ProviderID:  model.AIProviderCodex,
		Name:        "Codex",
		Status:      model.AIProviderFetching,
		Plan:        "pro",
		Windows:     []model.AIQuotaWindow{{Key: "previous"}},
		FetchedAtMS: 12345,
	}}

	facade, ok := newOAuthProviderFacade(model.AIProviderCodex)
	if !ok {
		t.Fatal("expected codex facade")
	}
	svc.refreshOAuthProviderWithToken("conn-rotated", oldToken, facade)

	if savedProviderID != string(model.AIProviderCodex) || savedConnectionID != "conn-rotated" || savedToken.AccessToken != "new-token" || savedToken.RefreshToken != "new-refresh" {
		t.Fatalf("unexpected saved token: provider=%s connection=%s token=%+v", savedProviderID, savedConnectionID, savedToken)
	}
	if svc.aiTokens["conn-rotated"].AccessToken != "new-token" {
		t.Fatalf("expected rotated token cached, got %+v", svc.aiTokens["conn-rotated"])
	}
	provider := svc.providerByConnectionID("conn-rotated")
	if provider.Status != model.AIProviderError || provider.Error == "" {
		t.Fatalf("expected provider error state, got %+v", provider)
	}
	if provider.Plan != "pro" || len(provider.Windows) != 1 || provider.Windows[0].Key != "previous" || provider.FetchedAtMS != 12345 {
		t.Fatalf("expected prior usage preserved, got %+v", provider)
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

func TestAddAIProviderRejectsLiteLLMGenericPath(t *testing.T) {
	svc := &Service{oauthFlows: map[string]ai.PKCEFlow{}, aiTokens: map[string]ai.OAuthToken{}, copilotPollSeqByID: map[string]uint64{}}
	got, err := svc.AddAIProvider("litellm")
	if err == nil || err.Error() != "litellm requires base url, api key, and budget threshold" {
		t.Fatalf("unexpected result: provider=%+v err=%v", got, err)
	}
	if len(svc.state.AIProviders) != 0 {
		t.Fatalf("expected no providers added, got %+v", svc.state.AIProviders)
	}
}

func TestStartAIProviderLoginRejectsLiteLLM(t *testing.T) {
	svc := &Service{oauthFlows: map[string]ai.PKCEFlow{}, aiTokens: map[string]ai.OAuthToken{}, copilotPollSeqByID: map[string]uint64{}}
	svc.state.AIProviders = []model.AIProviderState{{ID: "litellm-1", ProviderID: model.AIProviderLiteLLM, Name: "LiteLLM"}}
	flow, err := svc.StartAIProviderLogin("litellm-1")
	if err == nil || err.Error() != "litellm uses api key configuration" {
		t.Fatalf("unexpected result: flow=%+v err=%v", flow, err)
	}
	if len(svc.oauthFlows) != 0 {
		t.Fatalf("expected no oauth flows, got %+v", svc.oauthFlows)
	}
}

func TestBudgetAlertAtThreshold(t *testing.T) {
	alert := budgetAlert("LiteLLM", 10, 10)
	if alert == nil || alert.Message == "" || alert.SpendUSD != 10 || alert.ThresholdUSD != 10 {
		t.Fatalf("unexpected alert: %+v", alert)
	}
	if got := budgetAlert("LiteLLM", 9.99, 10); got != nil {
		t.Fatalf("expected nil alert below threshold, got %+v", got)
	}
}

func TestRefreshLiteLLMWithTokenSetsBudgetAlert(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer user-key" {
			t.Fatalf("unexpected authorization header: %s", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"key":"sk-test","info":{"spend":12.5}}`))
	}))
	defer ts.Close()

	svc := &Service{oauthFlows: map[string]ai.PKCEFlow{}, aiTokens: map[string]ai.OAuthToken{}, copilotPollSeqByID: map[string]uint64{}}
	svc.state.AIProviders = []model.AIProviderState{{
		ID:                 "litellm-1",
		ProviderID:         model.AIProviderLiteLLM,
		Name:               "LiteLLM",
		BaseURL:            ts.URL,
		BudgetThresholdUSD: 10,
		Status:             model.AIProviderFetching,
	}}

	svc.refreshLiteLLMWithToken("litellm-1", ai.OAuthToken{AccessToken: "user-key"})

	provider := svc.providerByConnectionID("litellm-1")
	if provider.Status != model.AIProviderReady || len(provider.Windows) != 1 {
		t.Fatalf("unexpected provider state: %+v", provider)
	}
	window := provider.Windows[0]
	if window.Unit != "usd" || window.Used != 12.5 {
		t.Fatalf("unexpected usage window: %+v", window)
	}
	if provider.BudgetAlert == nil || provider.BudgetAlert.SpendUSD != 12.5 || provider.BudgetAlert.ThresholdUSD != 10 {
		t.Fatalf("unexpected budget alert: %+v", provider.BudgetAlert)
	}
}
