package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"devtools-wails/internal/model"
)

func TestNormalizeWindow(t *testing.T) {
	w := NormalizeWindow("k", "label", 30, 100, "2026-06-01T00:00:00Z", false)
	if w.Remaining != 70 || w.UsedPercent != 30 || w.RemainingPercent != 70 {
		t.Fatalf("unexpected window: %+v", w)
	}
}

func TestPKCECodexAuthorizeParams(t *testing.T) {
	flow, err := NewPKCEFlow(CodexConfig)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(flow.AuthorizeURL)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if q.Get("redirect_uri") != "http://localhost:1455/auth/callback" {
		t.Fatalf("unexpected redirect_uri: %s", q.Get("redirect_uri"))
	}
	if !strings.Contains(q.Get("scope"), "api.connectors.invoke") {
		t.Fatalf("missing codex scope: %s", q.Get("scope"))
	}
	if q.Get("id_token_add_organizations") != "true" || q.Get("codex_cli_simplified_flow") != "true" || q.Get("originator") == "" {
		t.Fatalf("missing codex params: %v", q)
	}
}

func TestPKCEClaudeAuthorizeParams(t *testing.T) {
	flow, err := NewPKCEFlow(ClaudeConfig)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(flow.AuthorizeURL)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if !strings.HasPrefix(flow.AuthorizeURL, "https://claude.ai/oauth/authorize?") {
		t.Fatalf("unexpected authorize URL: %s", flow.AuthorizeURL)
	}
	if q.Get("redirect_uri") != "https://console.anthropic.com/oauth/code/callback" || q.Get("code") != "true" {
		t.Fatalf("bad claude query: %v", q)
	}
}

func TestParseCallbackCodeVariants(t *testing.T) {
	cases := []struct {
		in, code, state string
	}{
		{"https://example/callback?code=abc&state=s0", "abc", "s0"},
		{"https://example/callback#code=abc&state=s1", "abc", "s1"},
		{"code=xyz&state=s2", "xyz", "s2"},
		{"authorization code: qwe123", "qwe123", ""},
		{"abc123#_=_", "abc123", ""},
		{"abc123&foo=bar", "abc123", ""},
	}
	for _, tc := range cases {
		code, state, err := ParseCallbackCode(tc.in)
		if err != nil || code != tc.code || state != tc.state {
			t.Fatalf("parse failed for %q: code=%q state=%q err=%v", tc.in, code, state, err)
		}
	}
}

func TestExchangeCodeClaudeSendsJSONWithState(t *testing.T) {
	var got map[string]any
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Content-Type") != "application/json" {
			t.Fatalf("wrong content-type: %s", r.Header.Get("Content-Type"))
		}
		if r.Header.Get("Origin") != "https://claude.ai" {
			t.Fatalf("missing origin")
		}
		defer r.Body.Close()
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"tok"}`))
	}))
	defer ts.Close()
	cfg := ClaudeConfig
	cfg.TokenURL = ts.URL
	_, err := ExchangeCode(context.Background(), cfg, "code123", "verifier123", "state123")
	if err != nil {
		t.Fatal(err)
	}
	if got["state"] != "state123" {
		t.Fatalf("missing state in payload: %#v", got)
	}
}

func TestFetchLiteLLMUsageUsesBearerUserKeyAndNoKeyQuery(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/key/info" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer user-key" {
			t.Fatalf("unexpected authorization header: %s", got)
		}
		if got := r.URL.Query().Get("key"); got != "" {
			t.Fatalf("unexpected key query: %s", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"key":"sk-test","info":{"spend":12.5}}`))
	}))
	defer ts.Close()

	got, err := FetchLiteLLMUsage(context.Background(), ts.URL, "user-key", 10)
	if err != nil {
		t.Fatal(err)
	}
	if got.SpendUSD != 12.5 || len(got.Windows) != 1 {
		t.Fatalf("unexpected usage result: %+v", got)
	}
	window := got.Windows[0]
	if window.Unit != "usd" || window.Used != 12.5 || window.Total != 10 || window.Remaining != 0 || window.UsedPercent != 100 {
		t.Fatalf("unexpected window: %+v", window)
	}
}

func TestNormalizeLiteLLMBaseURLRejectsBadURL(t *testing.T) {
	for _, raw := range []string{"", "/relative", "ftp://example.com", "https://example.com/path?q=1", "https://example.com/path#frag"} {
		if _, err := NormalizeLiteLLMBaseURL(raw); err == nil {
			t.Fatalf("expected error for %q", raw)
		}
	}
}
func TestNewPKCEProviderStrategyOnlyCodexClaude(t *testing.T) {
	codex, ok := NewPKCEProviderStrategy(model.AIProviderCodex)
	if !ok || codex.ID() != model.AIProviderCodex || codex.Config().ClientID == "" {
		t.Fatalf("unexpected codex strategy: strategy=%#v ok=%v", codex, ok)
	}
	claude, ok := NewPKCEProviderStrategy(model.AIProviderClaude)
	if !ok || claude.ID() != model.AIProviderClaude || claude.Config().ClientID == "" {
		t.Fatalf("unexpected claude strategy: strategy=%#v ok=%v", claude, ok)
	}
	if got, ok := NewPKCEProviderStrategy(model.AIProviderCopilot); ok || got != nil {
		t.Fatalf("expected no copilot strategy, got strategy=%#v ok=%v", got, ok)
	}
	if got, ok := NewPKCEProviderStrategy(model.AIProviderLiteLLM); ok || got != nil {
		t.Fatalf("expected no litellm strategy, got strategy=%#v ok=%v", got, ok)
	}
}
