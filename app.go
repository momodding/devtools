package main

import (
	"errors"
	"net/url"
	"strings"

	"devtools-wails/internal/copilot"
	"devtools-wails/internal/model"
	"devtools-wails/internal/state"
	"devtools-wails/internal/system"
)

type App struct{ svc *state.Service }

func NewApp() *App { return &App{svc: state.NewService()} }

func (a *App) Snapshot() state.Snapshot                        { return a.svc.Snapshot() }
func (a *App) AddAccountFromURI(uri string) error              { return a.svc.AddAccountFromURI(uri) }
func (a *App) AddAccountFromQRImage(data string) error         { return a.svc.AddAccountFromQRImage(data) }
func (a *App) CaptureScreenAndAddAccount() error               { return a.svc.CaptureScreenAndAddAccount() }
func (a *App) DeleteAccount(id string)                         { a.svc.DeleteAccount(id) }
func (a *App) ForceNextPeriod(id string) string                { return a.svc.ForceNextPeriod(id) }
func (a *App) CopyTotpCode(id string) (string, error)          { return a.svc.CopyTotpCode(id) }
func (a *App) StartCopilotLogin() (copilot.StartedFlow, error) { return a.svc.StartCopilotLogin() }
func (a *App) RefreshCopilot() error                           { return a.svc.RefreshCopilot() }
func (a *App) SignOutCopilot() error                           { return a.svc.SignOutCopilot() }
func (a *App) AddAIProvider(provider string) (model.AIProviderState, error) {
	return a.svc.AddAIProvider(provider)
}
func (a *App) AddLiteLLMProvider(baseURL, apiKey string, budgetThresholdUSD float64) (model.AIProviderState, error) {
	return a.svc.AddLiteLLMProvider(baseURL, apiKey, budgetThresholdUSD)
}
func (a *App) AddAIProviderWithBudgetThreshold(provider string, budgetThresholdUSD float64) (model.AIProviderState, error) {
	return a.svc.AddAIProviderWithBudgetThreshold(provider, budgetThresholdUSD)
}
func (a *App) StartAIProviderLogin(connectionID string) (model.AIProviderLoginFlow, error) {
	return a.svc.StartAIProviderLogin(connectionID)
}
func (a *App) CompleteAIProviderLogin(connectionID string, callbackURLOrCode string) error {
	return a.svc.CompleteAIProviderLogin(connectionID, callbackURLOrCode)
}
func (a *App) RefreshAIProviderUsage(connectionID string) error {
	return a.svc.RefreshAIProviderUsage(connectionID)
}
func (a *App) SignOutAIProvider(connectionID string) error {
	return a.svc.SignOutAIProvider(connectionID)
}
func (a *App) SetAIProviderBudgetThreshold(connectionID string, budgetThresholdUSD float64) (model.AIProviderState, error) {
	return a.svc.SetAIProviderBudgetThreshold(connectionID, budgetThresholdUSD)
}
func (a *App) UpsertSshConfig(cfg model.SshConfig) error { return a.svc.UpsertSshConfig(cfg) }
func (a *App) DeleteSshConfig(id string) error           { return a.svc.DeleteSshConfig(id) }
func (a *App) RunSshConfig(id string) error              { return a.svc.RunSshConfig(id) }
func (a *App) SetCloseAction(action model.CloseAction)   { a.svc.SetCloseAction(action) }
func (a *App) SetLaunchAtLogin(enabled bool) error       { return a.svc.SetLaunchAtLogin(enabled) }
func (a *App) OpenExternalURL(rawURL string) error {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return err
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return errors.New("only http and https URLs are allowed")
	}
	if parsed.Host == "" {
		return errors.New("url host is required")
	}
	return system.OpenExternalURL(parsed.String())
}
