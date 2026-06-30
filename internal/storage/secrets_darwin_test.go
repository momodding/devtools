package storage

import (
	"testing"

	"devtools-wails/internal/ai"
)

func TestOAuthTokenMarshalRoundTrip(t *testing.T) {
	in := ai.OAuthToken{AccessToken: "acc", RefreshToken: "ref", TokenType: "Bearer", Scope: "a b", ExpiryUnix: 1700000000, AccountID: "acct"}
	b, err := marshalOAuthToken(in)
	if err != nil {
		t.Fatal(err)
	}
	out, err := unmarshalOAuthToken(b)
	if err != nil {
		t.Fatal(err)
	}
	if out.AccessToken != in.AccessToken || out.RefreshToken != in.RefreshToken || out.AccountID != in.AccountID {
		t.Fatalf("round trip mismatch: %+v", out)
	}
}

func TestAIProviderKeyingHelpers(t *testing.T) {
	if got := aiProviderService("copilot"); got != copilotService {
		t.Fatalf("unexpected copilot service: %s", got)
	}
	if got := aiProviderService("codex"); got != codexService {
		t.Fatalf("unexpected codex service: %s", got)
	}
	if got := aiProviderService("claude"); got != claudeService {
		t.Fatalf("unexpected claude service: %s", got)
	}
	if got := aiProviderService("litellm"); got != "dev.omp.devtools.ai.litellm" {
		t.Fatalf("unexpected litellm service: %s", got)
	}
	if got := aiProviderAccount("conn-1"); got != "oauth:conn-1" {
		t.Fatalf("unexpected account key: %s", got)
	}
}
