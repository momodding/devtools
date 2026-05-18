package storage

import (
	"encoding/json"

	"devtools-wails/internal/ai"
	"devtools-wails/internal/model"
)

const (
	totpService         = "dev.omp.devtools.totp"
	copilotService      = "dev.omp.devtools.copilot"
	copilotAccount      = "github-oauth"
	codexService        = "dev.omp.devtools.codex"
	claudeService       = "dev.omp.devtools.claude"
	legacyCodexAccount  = "openai-oauth"
	legacyClaudeAccount = "anthropic-oauth"
	aesService          = "dev.omp.devtools.aes"
	aesAccount          = "ssh-key"
)

func SaveTotpSecret(account model.TotpAccount, secretBase32 string) error {
	return keychainSave(totpService, account.ID, []byte(secretBase32))
}
func LoadTotpSecret(accountID string) (string, error) {
	b, err := keychainLoad(totpService, accountID)
	return string(b), err
}
func DeleteTotpSecret(accountID string) error { return keychainDelete(totpService, accountID) }

func SaveCopilotToken(token string) error {
	return keychainSave(copilotService, copilotAccount, []byte(token))
}
func LoadCopilotToken() (string, error) {
	b, err := keychainLoad(copilotService, copilotAccount)
	return string(b), err
}
func DeleteCopilotToken() error { return keychainDelete(copilotService, copilotAccount) }
func SaveAIProviderToken(providerID, connectionID string, token ai.OAuthToken) error {
	return saveOAuthToken(aiProviderService(providerID), aiProviderAccount(connectionID), token)
}

func LoadAIProviderToken(providerID, connectionID string) (ai.OAuthToken, error) {
	return loadOAuthToken(aiProviderService(providerID), aiProviderAccount(connectionID))
}

func DeleteAIProviderToken(providerID, connectionID string) error {
	return keychainDelete(aiProviderService(providerID), aiProviderAccount(connectionID))
}

func LoadLegacyCodexToken() (ai.OAuthToken, error) {
	return loadOAuthToken(codexService, legacyCodexAccount)
}

func DeleteLegacyCodexToken() error { return keychainDelete(codexService, legacyCodexAccount) }

func LoadLegacyClaudeToken() (ai.OAuthToken, error) {
	return loadOAuthToken(claudeService, legacyClaudeAccount)
}

func DeleteLegacyClaudeToken() error { return keychainDelete(claudeService, legacyClaudeAccount) }
func aiProviderService(providerID string) string {
	switch providerID {
	case string(model.AIProviderCopilot):
		return copilotService
	case string(model.AIProviderCodex):
		return codexService
	case string(model.AIProviderClaude):
		return claudeService
	default:
		return "dev.omp.devtools.ai." + providerID
	}
}

func aiProviderAccount(connectionID string) string {
	return "oauth:" + connectionID
}

func saveOAuthToken(service, account string, token ai.OAuthToken) error {
	b, err := marshalOAuthToken(token)
	if err != nil {
		return err
	}
	return keychainSave(service, account, b)
}

func loadOAuthToken(service, account string) (ai.OAuthToken, error) {
	b, err := keychainLoad(service, account)
	if err != nil {
		return ai.OAuthToken{}, err
	}
	return unmarshalOAuthToken(b)
}

func marshalOAuthToken(token ai.OAuthToken) ([]byte, error) {
	return json.Marshal(token)
}

func unmarshalOAuthToken(data []byte) (ai.OAuthToken, error) {
	var token ai.OAuthToken
	if err := json.Unmarshal(data, &token); err != nil {
		return ai.OAuthToken{}, err
	}
	return token, nil
}
