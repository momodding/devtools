package state

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"devtools-wails/internal/ai"
	"devtools-wails/internal/copilot"
	"devtools-wails/internal/model"
	"devtools-wails/internal/qr"
	sshrun "devtools-wails/internal/ssh"
	"devtools-wails/internal/storage"
	"devtools-wails/internal/totp"
)

func normalizeAccount(a model.TotpAccount) model.TotpAccount {
	if a.Algorithm == "" {
		a.Algorithm = model.SHA1
	}
	if a.Digits < 6 || a.Digits > 8 {
		a.Digits = 6
	}
	if a.Period <= 0 {
		a.Period = 30
	}
	return a
}

type TotpSnapshot struct {
	Account          model.TotpAccount `json:"account"`
	Code             string            `json:"code"`
	SecondsRemaining int               `json:"secondsRemaining"`
}

type Snapshot struct {
	Accounts                       []model.TotpAccount         `json:"accounts"`
	SshConfigs                     []model.SshConfig           `json:"sshConfigs"`
	SshRuntime                     model.SshRuntimeStatus      `json:"sshRuntime"`
	TotpSnapshots                  []TotpSnapshot              `json:"totpSnapshots"`
	ScreenCapturePermissionGranted bool                        `json:"screenCapturePermissionGranted"`
	Copilot                        model.CopilotState          `json:"copilot"`
	AIProviders                    []model.AIProviderState     `json:"aiProviders"`
	SupportedAIProviders           []model.AISupportedProvider `json:"supportedAIProviders"`
	Settings                       model.AppSettings           `json:"settings"`
}

type Service struct {
	mu                 sync.RWMutex
	state              Snapshot
	offsets            map[string]int64
	aiTokens           map[string]ai.OAuthToken
	copilotPollSeqByID map[string]uint64
	oauthFlows         map[string]ai.PKCEFlow
}

var (
	lookupPath                     = exec.LookPath
	screenCapturePermissionGranted = qr.ScreenCapturePermissionGranted
	loadAIProviderToken            = storage.LoadAIProviderToken
	saveAIProviderToken            = storage.SaveAIProviderToken
	deleteAIProviderToken          = storage.DeleteAIProviderToken
	loadAIProviderConnections      = storage.LoadAIProviderConnections
	saveAIProviderConnections      = storage.SaveAIProviderConnections
	loadLegacyCodexToken           = storage.LoadLegacyCodexToken
	deleteLegacyCodexToken         = storage.DeleteLegacyCodexToken
	loadLegacyClaudeToken          = storage.LoadLegacyClaudeToken
	deleteLegacyClaudeToken        = storage.DeleteLegacyClaudeToken
)

func NewService() *Service {
	s := &Service{
		offsets:            map[string]int64{},
		aiTokens:           map[string]ai.OAuthToken{},
		copilotPollSeqByID: map[string]uint64{},
		oauthFlows:         map[string]ai.PKCEFlow{},
	}
	for _, a := range storage.LoadAccounts() {
		s.state.Accounts = append(s.state.Accounts, normalizeAccount(a))
	}
	s.state.SshConfigs = storage.LoadSshConfigs()
	s.state.SshRuntime = detectSshRuntimeStatus()
	s.state.Settings = storage.LoadSettings()
	s.state.ScreenCapturePermissionGranted = screenCapturePermissionGranted()
	s.state.Copilot = copilot.SignedOutState()
	s.state.SupportedAIProviders = supportedAIProviders()
	s.migrateLegacyProviderTokens()
	s.state.AIProviders = loadAIProviderStates()
	for _, provider := range s.state.AIProviders {
		tok, err := loadAIProviderToken(string(provider.ProviderID), provider.ID)
		if err != nil || strings.TrimSpace(tok.AccessToken) == "" {
			continue
		}
		s.aiTokens[provider.ID] = tok
		s.setProviderStatusByConnection(provider.ID, model.AIProviderFetching, "")
		switch provider.ProviderID {
		case model.AIProviderCopilot:
			go s.refreshCopilotWithToken(provider.ID, tok.AccessToken)
		case model.AIProviderCodex, model.AIProviderClaude:
			if facade, ok := newOAuthProviderFacade(provider.ProviderID); ok {
				go s.refreshOAuthProviderWithToken(provider.ID, tok, facade)
			}
		case model.AIProviderLiteLLM:
			go s.refreshLiteLLMWithToken(provider.ID, tok)
		}
	}
	go s.tick()
	return s
}

func detectSshRuntimeStatus() model.SshRuntimeStatus {
	missing := make([]string, 0, 2)
	if _, err := lookupPath("ssh"); err != nil {
		missing = append(missing, "ssh")
	}
	if _, err := lookupPath("expect"); err != nil {
		missing = append(missing, "expect")
	}
	if len(missing) == 0 {
		return model.SshRuntimeStatus{Ready: true}
	}
	hints := make([]string, 0, len(missing))
	for _, bin := range missing {
		if bin == "expect" {
			hints = append(hints, "brew install expect")
			continue
		}
		hints = append(hints, "install "+bin)
	}
	return model.SshRuntimeStatus{
		Ready:       false,
		Missing:     missing,
		InstallHint: strings.Join(hints, "; "),
	}
}

func (s *Service) tick() {
	for {
		s.compute()
		time.Sleep(time.Second - time.Duration(time.Now().UnixMilli()%1000)*time.Millisecond)
	}
}

func (s *Service) compute() {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().Unix()
	s.state.ScreenCapturePermissionGranted = screenCapturePermissionGranted()
	out := make([]TotpSnapshot, 0, len(s.state.Accounts))
	for _, a := range s.state.Accounts {
		a = normalizeAccount(a)
		sec, _ := storage.LoadTotpSecret(a.ID)
		code := "------"
		if key, err := totp.DecodeBase32(sec); err == nil {
			if c, err := totp.Generate(key, now+s.offsets[a.ID], a.Digits, a.Period, a.Algorithm); err == nil {
				code = c
			}
		}
		out = append(out, TotpSnapshot{Account: a, Code: code, SecondsRemaining: totp.SecondsRemaining(now+s.offsets[a.ID], a.Period)})
	}
	s.state.TotpSnapshots = out
}

func (s *Service) Snapshot() Snapshot { s.mu.RLock(); defer s.mu.RUnlock(); return s.state }

func (s *Service) AddAccountFromURI(uri string) error {
	p, err := totp.ParseOTPAuth(uri)
	if err != nil {
		return err
	}
	a := normalizeAccount(model.TotpAccount{ID: uuid.NewString(), Issuer: p.Issuer, Label: p.Label, Algorithm: p.Algorithm, Digits: p.Digits, Period: p.Period})
	if err = storage.SaveTotpSecret(a, p.SecretBase32); err != nil {
		return err
	}
	s.mu.Lock()
	s.state.Accounts = append(s.state.Accounts, a)
	accounts := append([]model.TotpAccount(nil), s.state.Accounts...)
	s.mu.Unlock()
	_ = storage.SaveAccounts(accounts)
	s.compute()
	return nil
}

func parseDataURLBase64(data string) ([]byte, error) {
	trimmed := strings.TrimSpace(data)
	if trimmed == "" {
		return nil, errors.New("empty image data")
	}
	if i := strings.Index(trimmed, ","); strings.HasPrefix(trimmed, "data:") && i > 0 {
		trimmed = trimmed[i+1:]
	}
	return base64.StdEncoding.DecodeString(trimmed)
}

func (s *Service) AddAccountFromQRImage(dataBase64 string) error {
	data, err := parseDataURLBase64(dataBase64)
	if err != nil {
		return err
	}
	decoded, err := qr.DecodeFromBytes(data)
	if err != nil {
		return err
	}
	return s.AddAccountFromURI(decoded)
}

func (s *Service) CaptureScreenAndAddAccount() error {
	path, err := qr.CaptureInteractiveToTemp()
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(path) }()
	decoded, err := qr.DecodeFromImagePath(path)
	if err != nil {
		return err
	}
	return s.AddAccountFromURI(decoded)
}

func (s *Service) CopyTotpCode(accountID string) (string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, snap := range s.state.TotpSnapshots {
		if snap.Account.ID == accountID {
			if snap.Code == "" || snap.Code == "------" {
				return "", errors.New("code unavailable")
			}
			return snap.Code, nil
		}
	}
	return "", errors.New("account not found")
}

func (s *Service) DeleteAccount(id string) {
	s.mu.Lock()
	next := make([]model.TotpAccount, 0, len(s.state.Accounts))
	for _, a := range s.state.Accounts {
		if a.ID != id {
			next = append(next, a)
		}
	}
	delete(s.offsets, id)
	s.state.Accounts = next
	s.mu.Unlock()
	_ = storage.DeleteTotpSecret(id)
	_ = storage.SaveAccounts(next)
}

func (s *Service) ForceNextPeriod(accountID string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, a := range s.state.Accounts {
		if a.ID != accountID {
			continue
		}
		s.offsets[accountID] += int64(a.Period)
		sec, err := storage.LoadTotpSecret(accountID)
		if err != nil {
			return ""
		}
		key, err := totp.DecodeBase32(sec)
		if err != nil {
			return ""
		}
		code, err := totp.Generate(key, time.Now().Unix()+s.offsets[accountID], a.Digits, a.Period, a.Algorithm)
		if err != nil {
			return ""
		}
		return code
	}
	return ""
}

func (s *Service) UpsertSshConfig(cfg model.SshConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if cfg.Port == 0 {
		cfg.Port = 22
	}
	next := make([]model.SshConfig, 0, len(s.state.SshConfigs)+1)
	updated := false
	for _, item := range s.state.SshConfigs {
		if item.ID == cfg.ID {
			next = append(next, cfg)
			updated = true
			continue
		}
		next = append(next, item)
	}
	if !updated {
		next = append(next, cfg)
	}
	if err := storage.SaveSshConfigs(next); err != nil {
		return err
	}
	s.state.SshConfigs = next
	return nil
}

func (s *Service) DeleteSshConfig(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := make([]model.SshConfig, 0, len(s.state.SshConfigs))
	for _, c := range s.state.SshConfigs {
		if c.ID != id {
			next = append(next, c)
		}
	}
	if err := storage.SaveSshConfigs(next); err != nil {
		return err
	}
	s.state.SshConfigs = next
	return nil
}

func (s *Service) RunSshConfig(id string) error {
	s.mu.RLock()
	runtime := s.state.SshRuntime
	var cfg model.SshConfig
	found := false
	for _, item := range s.state.SshConfigs {
		if item.ID == id {
			cfg = item
			found = true
			break
		}
	}
	s.mu.RUnlock()

	if !runtime.Ready {
		return fmt.Errorf("ssh runtime dependencies missing: %s", strings.Join(runtime.Missing, ", "))
	}
	if !found {
		return errors.New("ssh config not found")
	}
	if strings.TrimSpace(cfg.Host) == "" || strings.TrimSpace(cfg.User) == "" {
		return errors.New("ssh config requires host and user")
	}
	if cfg.Port <= 0 {
		cfg.Port = 22
	}

	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return sshrun.Launch(cfg, sshrun.BuildTerminalHelperCommand(exe, cfg.ID))
}

func supportedAIProviders() []model.AISupportedProvider {
	return []model.AISupportedProvider{
		{ID: model.AIProviderCopilot, Name: "GitHub Copilot", LoginMethod: model.AIProviderLoginDevice},
		{ID: model.AIProviderCodex, Name: "Codex", LoginMethod: model.AIProviderLoginOAuth},
		{ID: model.AIProviderClaude, Name: "Claude", LoginMethod: model.AIProviderLoginOAuth},
		{ID: model.AIProviderLiteLLM, Name: "LiteLLM", LoginMethod: model.AIProviderLoginAPIKey},
	}
}

func loadAIProviderStates() []model.AIProviderState {
	connections := loadAIProviderConnections()
	out := make([]model.AIProviderState, 0, len(connections))
	for _, item := range connections {
		out = append(out, model.AIProviderState{
			ID:                 item.ID,
			ProviderID:         item.ProviderID,
			Name:               item.Name,
			Status:             model.AIProviderSignedOut,
			BaseURL:            item.BaseURL,
			BudgetThresholdUSD: item.BudgetThresholdUSD,
		})
	}
	return out
}

func (s *Service) migrateLegacyProviderTokens() {
	connections := loadAIProviderConnections()
	changed := false
	ensureConnection := func(providerID model.AIProviderID, name string) model.AIProviderConnection {
		for _, item := range connections {
			if item.ProviderID == providerID {
				return item
			}
		}
		conn := model.AIProviderConnection{
			ID:         uuid.NewString(),
			ProviderID: providerID,
			Name:       name,
			CreatedAt:  time.Now().UnixMilli(),
		}
		connections = append(connections, conn)
		changed = true
		return conn
	}
	if tok, err := loadLegacyCodexToken(); err == nil && strings.TrimSpace(tok.AccessToken) != "" {
		conn := ensureConnection(model.AIProviderCodex, "Codex")
		_ = saveAIProviderToken(string(model.AIProviderCodex), conn.ID, tok)
		_ = deleteLegacyCodexToken()
	}
	if tok, err := loadLegacyClaudeToken(); err == nil && strings.TrimSpace(tok.AccessToken) != "" {
		conn := ensureConnection(model.AIProviderClaude, "Claude")
		_ = saveAIProviderToken(string(model.AIProviderClaude), conn.ID, tok)
		_ = deleteLegacyClaudeToken()
	}
	if changed {
		_ = saveAIProviderConnections(connections)
	}
}

func (s *Service) upsertProvider(next model.AIProviderState) {
	for idx := range s.state.AIProviders {
		if s.state.AIProviders[idx].ID == next.ID {
			s.state.AIProviders[idx] = next
			return
		}
	}
	s.state.AIProviders = append(s.state.AIProviders, next)
}

func (s *Service) providerIndexByConnectionID(connectionID string) int {
	for idx := range s.state.AIProviders {
		if s.state.AIProviders[idx].ID == connectionID {
			return idx
		}
	}
	return -1
}

func (s *Service) providerByConnectionID(connectionID string) model.AIProviderState {
	for _, item := range s.state.AIProviders {
		if item.ID == connectionID {
			return item
		}
	}
	return model.AIProviderState{ID: connectionID, Name: connectionID, Status: model.AIProviderSignedOut}
}

func (s *Service) setProviderStatusByConnection(connectionID string, status model.AIProviderStatus, errMsg string) {
	state := s.providerByConnectionID(connectionID)
	state.Status = status
	state.Error = errMsg
	s.upsertProvider(state)
}

func (s *Service) setCopilotProviderState(connectionID string, status model.AIProviderStatus, flow *model.AIProviderLoginFlow, quota *model.CopilotQuota, errMsg string) {
	s.mu.Lock()
	provider := s.providerByConnectionID(connectionID)
	provider.Status = status
	provider.Error = errMsg
	provider.LoginFlow = flow
	if quota != nil {
		provider.Plan = quota.Plan
		provider.Windows = []model.AIQuotaWindow{copilot.QuotaWindow(*quota)}
		provider.FetchedAtMS = quota.FetchedAtMS
	}
	s.upsertProvider(provider)
	s.mu.Unlock()
}
func (s *Service) clearProviderSessionForInvalidAuth(connectionID string) {
	connectionID = strings.TrimSpace(connectionID)
	if connectionID == "" {
		return
	}
	s.mu.Lock()
	idx := s.providerIndexByConnectionID(connectionID)
	if idx < 0 {
		s.mu.Unlock()
		return
	}
	state := s.state.AIProviders[idx]
	if state.ProviderID == model.AIProviderCopilot {
		s.copilotPollSeqByID[connectionID]++
	}
	delete(s.aiTokens, connectionID)
	delete(s.oauthFlows, connectionID)
	delete(s.copilotPollSeqByID, connectionID)
	state.Status = model.AIProviderSignedOut
	state.Error = ""
	state.LoginFlow = nil
	state.Plan = ""
	state.Windows = nil
	state.FetchedAtMS = 0
	state.BudgetAlert = nil
	s.state.AIProviders[idx] = state
	s.mu.Unlock()
	_ = deleteAIProviderToken(string(state.ProviderID), connectionID)
}

func (s *Service) refreshCopilotWithToken(connectionID, token string) {
	quota, err := copilot.FetchQuota(context.Background(), token)
	if err != nil {
		if apiErr, ok := err.(copilot.ApiError); ok && apiErr.Status == 401 {
			s.clearProviderSessionForInvalidAuth(connectionID)
			return
		}
		s.mu.RLock()
		state := s.providerByConnectionID(connectionID)
		s.mu.RUnlock()
		prev := state.Plan
		var prevQuota *model.CopilotQuota
		if len(state.Windows) > 0 {
			prevQuota = &model.CopilotQuota{Plan: prev, FetchedAtMS: state.FetchedAtMS}
		}
		s.setCopilotProviderState(connectionID, model.AIProviderError, state.LoginFlow, prevQuota, err.Error())
		return
	}
	s.mu.Lock()
	s.aiTokens[connectionID] = ai.OAuthToken{AccessToken: token}
	s.mu.Unlock()
	s.setCopilotProviderState(connectionID, model.AIProviderReady, nil, &quota, "")
}

func (s *Service) startCopilotLoginForConnection(connectionID string) (model.AIProviderLoginFlow, error) {
	s.setCopilotProviderState(connectionID, model.AIProviderStarting, nil, nil, "")
	flow, err := copilot.StartDeviceFlow(context.Background())
	if err != nil {
		s.setCopilotProviderState(connectionID, model.AIProviderError, nil, nil, err.Error())
		return model.AIProviderLoginFlow{}, err
	}
	loginFlow := model.AIProviderLoginFlow{Method: model.AIProviderLoginDevice, UserCode: flow.UserCode, VerificationURI: flow.VerificationURI, VerificationURIComplete: flow.VerificationURIComplete, ExpiresAtMS: flow.StartedAtMS + flow.ExpiresInSeconds*1000, IntervalMS: flow.IntervalSeconds * 1000}
	s.setCopilotProviderState(connectionID, model.AIProviderAwaiting, &loginFlow, nil, "")
	s.mu.Lock()
	s.copilotPollSeqByID[connectionID]++
	seq := s.copilotPollSeqByID[connectionID]
	s.mu.Unlock()
	go s.pollCopilotToken(connectionID, seq, flow)
	return loginFlow, nil
}

func (s *Service) pollCopilotToken(connectionID string, seq uint64, flow copilot.StartedFlow) {
	interval := flow.IntervalSeconds * 1000
	if interval <= 0 {
		interval = 5000
	}
	for {
		s.mu.RLock()
		currentSeq := s.copilotPollSeqByID[connectionID]
		s.mu.RUnlock()
		if currentSeq != seq {
			return
		}
		result, err := copilot.PollToken(context.Background(), flow)
		if err != nil {
			s.setCopilotProviderState(connectionID, model.AIProviderError, nil, nil, err.Error())
			return
		}
		switch result.Kind {
		case copilot.PollSuccess:
			tok := ai.OAuthToken{AccessToken: result.Token}
			if err = saveAIProviderToken(string(model.AIProviderCopilot), connectionID, tok); err != nil {
				s.setCopilotProviderState(connectionID, model.AIProviderError, nil, nil, err.Error())
				return
			}
			s.mu.Lock()
			s.aiTokens[connectionID] = tok
			s.mu.Unlock()
			s.setCopilotProviderState(connectionID, model.AIProviderFetching, nil, nil, "")
			s.refreshCopilotWithToken(connectionID, result.Token)
			return
		case copilot.PollContinue:
			if result.NextIntervalMS > 0 {
				interval = result.NextIntervalMS
			}
			time.Sleep(time.Duration(interval) * time.Millisecond)
		case copilot.PollFail:
			s.setCopilotProviderState(connectionID, model.AIProviderError, nil, nil, result.Reason)
			return
		}
	}
}

func (s *Service) StartCopilotLogin() (copilot.StartedFlow, error) {
	s.mu.RLock()
	var target string
	for _, p := range s.state.AIProviders {
		if p.ProviderID == model.AIProviderCopilot {
			target = p.ID
			break
		}
	}
	s.mu.RUnlock()
	if target == "" {
		created, err := s.AddAIProvider(string(model.AIProviderCopilot))
		if err != nil {
			return copilot.StartedFlow{}, err
		}
		target = created.ID
	}
	loginFlow, err := s.startCopilotLoginForConnection(target)
	if err != nil {
		return copilot.StartedFlow{}, err
	}
	return copilot.StartedFlow{UserCode: loginFlow.UserCode, VerificationURI: loginFlow.VerificationURI, VerificationURIComplete: loginFlow.VerificationURIComplete, ExpiresInSeconds: loginFlow.ExpiresAtMS / 1000, IntervalSeconds: loginFlow.IntervalMS / 1000}, nil
}

func (s *Service) RefreshCopilot() error {
	s.mu.RLock()
	var target string
	for _, p := range s.state.AIProviders {
		if p.ProviderID == model.AIProviderCopilot {
			target = p.ID
			break
		}
	}
	s.mu.RUnlock()
	if target == "" {
		return errors.New("copilot provider not found")
	}
	return s.RefreshAIProviderUsage(target)
}

func (s *Service) SignOutCopilot() error {
	s.mu.RLock()
	var target string
	for _, p := range s.state.AIProviders {
		if p.ProviderID == model.AIProviderCopilot {
			target = p.ID
			break
		}
	}
	s.mu.RUnlock()
	if target == "" {
		return nil
	}
	return s.SignOutAIProvider(target)
}

func providerDisplayName(providerID model.AIProviderID) string {
	switch providerID {
	case model.AIProviderCopilot:
		return "GitHub Copilot"
	case model.AIProviderCodex:
		return "Codex"
	case model.AIProviderClaude:
		return "Claude"
	case model.AIProviderLiteLLM:
		return "LiteLLM"
	default:
		return strings.Title(string(providerID))
	}
}

func validateBudgetThresholdUSD(thresholdUSD float64) error {
	if thresholdUSD < 0 || math.IsNaN(thresholdUSD) || math.IsInf(thresholdUSD, 0) {
		return errors.New("budget threshold must be zero or greater")
	}
	return nil
}

func (s *Service) AddAIProvider(provider string) (model.AIProviderState, error) {
	return s.AddAIProviderWithBudgetThreshold(provider, 0)
}

func (s *Service) AddAIProviderWithBudgetThreshold(provider string, budgetThresholdUSD float64) (model.AIProviderState, error) {
	id := model.AIProviderID(strings.TrimSpace(strings.ToLower(provider)))
	if id == model.AIProviderLiteLLM {
		return model.AIProviderState{}, errors.New("litellm requires base url, api key, and budget threshold")
	}
	if err := validateBudgetThresholdUSD(budgetThresholdUSD); err != nil {
		return model.AIProviderState{}, err
	}
	if id != model.AIProviderCopilot {
		if _, ok := newOAuthProviderFacade(id); !ok {
			return model.AIProviderState{}, errors.New("unsupported provider")
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	base := providerDisplayName(id)
	count := 1
	for _, item := range s.state.AIProviders {
		if item.ProviderID == id {
			count++
		}
	}
	name := base
	if count > 1 {
		name = fmt.Sprintf("%s %d", base, count)
	}
	next := model.AIProviderState{
		ID:                 uuid.NewString(),
		ProviderID:         id,
		Name:               name,
		Status:             model.AIProviderSignedOut,
		BudgetThresholdUSD: budgetThresholdUSD,
	}
	s.state.AIProviders = append(s.state.AIProviders, next)
	connections := loadAIProviderConnections()
	connections = append(connections, model.AIProviderConnection{
		ID:                 next.ID,
		ProviderID:         id,
		Name:               name,
		CreatedAt:          time.Now().UnixMilli(),
		BudgetThresholdUSD: budgetThresholdUSD,
	})
	if err := saveAIProviderConnections(connections); err != nil {
		s.state.AIProviders = s.state.AIProviders[:len(s.state.AIProviders)-1]
		return model.AIProviderState{}, err
	}
	return next, nil
}

func (s *Service) SetAIProviderBudgetThreshold(connectionID string, budgetThresholdUSD float64) (model.AIProviderState, error) {
	connectionID = strings.TrimSpace(connectionID)
	if connectionID == "" {
		return model.AIProviderState{}, errors.New("provider not found")
	}
	if err := validateBudgetThresholdUSD(budgetThresholdUSD); err != nil {
		return model.AIProviderState{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := s.providerIndexByConnectionID(connectionID)
	if idx < 0 {
		return model.AIProviderState{}, errors.New("provider not found")
	}
	connections := loadAIProviderConnections()
	saved := false
	for i := range connections {
		if connections[i].ID != connectionID {
			continue
		}
		connections[i].BudgetThresholdUSD = budgetThresholdUSD
		saved = true
		break
	}
	if !saved {
		return model.AIProviderState{}, errors.New("provider not found")
	}
	if err := saveAIProviderConnections(connections); err != nil {
		return model.AIProviderState{}, err
	}
	current := s.state.AIProviders[idx]
	current.BudgetThresholdUSD = budgetThresholdUSD
	if current.ProviderID == model.AIProviderLiteLLM {
		for i := range current.Windows {
			window := &current.Windows[i]
			if window.Key != "litellm_spend_threshold" {
				continue
			}
			window.Total = budgetThresholdUSD
			window.Remaining = math.Max(budgetThresholdUSD-window.Used, 0)
			if budgetThresholdUSD > 0 {
				window.UsedPercent = math.Min(math.Max((window.Used/budgetThresholdUSD)*100, 0), 100)
				window.RemainingPercent = math.Min(math.Max(100-window.UsedPercent, 0), 100)
				window.Unknown = false
			} else {
				window.UsedPercent = 0
				window.RemainingPercent = 0
				window.Unknown = true
			}
			current.BudgetAlert = budgetAlert(current.Name, window.Used, budgetThresholdUSD)
			break
		}
	} else {
		current.BudgetAlert = nil
	}
	s.state.AIProviders[idx] = current
	return current, nil
}

func (s *Service) AddLiteLLMProvider(baseURL, apiKey string, budgetThresholdUSD float64) (model.AIProviderState, error) {
	normalizedBaseURL, err := ai.NormalizeLiteLLMBaseURL(baseURL)
	if err != nil {
		return model.AIProviderState{}, err
	}
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		return model.AIProviderState{}, errors.New("litellm api key is required")
	}
	if !(budgetThresholdUSD > 0) {
		return model.AIProviderState{}, errors.New("litellm budget threshold must be greater than zero")
	}
	s.mu.Lock()
	base := providerDisplayName(model.AIProviderLiteLLM)
	count := 1
	for _, item := range s.state.AIProviders {
		if item.ProviderID == model.AIProviderLiteLLM {
			count++
		}
	}
	name := base
	if count > 1 {
		name = fmt.Sprintf("%s %d", base, count)
	}
	id := uuid.NewString()
	tok := ai.OAuthToken{AccessToken: apiKey}
	if err := saveAIProviderToken(string(model.AIProviderLiteLLM), id, tok); err != nil {
		s.mu.Unlock()
		return model.AIProviderState{}, err
	}
	connections := loadAIProviderConnections()
	connection := model.AIProviderConnection{
		ID:                 id,
		ProviderID:         model.AIProviderLiteLLM,
		Name:               name,
		CreatedAt:          time.Now().UnixMilli(),
		BaseURL:            normalizedBaseURL,
		BudgetThresholdUSD: budgetThresholdUSD,
	}
	connections = append(connections, connection)
	if err := saveAIProviderConnections(connections); err != nil {
		s.mu.Unlock()
		_ = deleteAIProviderToken(string(model.AIProviderLiteLLM), id)
		return model.AIProviderState{}, err
	}
	next := model.AIProviderState{
		ID:                 id,
		ProviderID:         model.AIProviderLiteLLM,
		Name:               name,
		Status:             model.AIProviderFetching,
		BaseURL:            normalizedBaseURL,
		BudgetThresholdUSD: budgetThresholdUSD,
	}
	s.state.AIProviders = append(s.state.AIProviders, next)
	s.aiTokens[id] = tok
	s.mu.Unlock()
	go s.refreshLiteLLMWithToken(id, tok)
	return next, nil
}

func (s *Service) StartAIProviderLogin(connectionID string) (model.AIProviderLoginFlow, error) {
	connectionID = strings.TrimSpace(connectionID)
	s.mu.RLock()
	current := s.providerByConnectionID(connectionID)
	s.mu.RUnlock()
	if current.ProviderID == model.AIProviderCopilot {
		return s.startCopilotLoginForConnection(connectionID)
	}
	if current.ProviderID == model.AIProviderLiteLLM {
		return model.AIProviderLoginFlow{}, errors.New("litellm uses api key configuration")
	}
	facade, ok := newOAuthProviderFacade(current.ProviderID)
	if !ok {
		return model.AIProviderLoginFlow{}, errors.New("provider does not support oauth login")
	}
	flow, loginFlow, err := facade.StartLogin()
	if err != nil {
		return model.AIProviderLoginFlow{}, err
	}
	s.mu.Lock()
	s.oauthFlows[current.ID] = flow
	current.Status = model.AIProviderAwaiting
	current.LoginFlow = &loginFlow
	current.Error = ""
	s.upsertProvider(current)
	s.mu.Unlock()
	return loginFlow, nil
}

func (s *Service) CompleteAIProviderLogin(connectionID, callbackURLOrCode string) error {
	connectionID = strings.TrimSpace(connectionID)
	code, gotState, err := ai.ParseCallbackCode(callbackURLOrCode)
	if err != nil {
		return err
	}
	s.mu.RLock()
	current := s.providerByConnectionID(connectionID)
	flow, ok := s.oauthFlows[connectionID]
	s.mu.RUnlock()
	if !ok {
		return errors.New("login flow not started")
	}
	if gotState != "" && gotState != flow.State {
		return errors.New("oauth state mismatch")
	}
	facade, ok := newOAuthProviderFacade(current.ProviderID)
	if !ok {
		return errors.New("provider does not support oauth login")
	}
	tok, err := facade.CompleteLogin(context.Background(), code, flow)
	if err != nil {
		return err
	}
	if err = saveAIProviderToken(string(current.ProviderID), connectionID, tok); err != nil {
		return err
	}
	s.mu.Lock()
	s.aiTokens[connectionID] = tok
	delete(s.oauthFlows, connectionID)
	s.mu.Unlock()
	return s.RefreshAIProviderUsage(connectionID)
}

func budgetAlert(providerName string, spendUSD, thresholdUSD float64) *model.AIBudgetAlert {
	if thresholdUSD <= 0 || spendUSD < thresholdUSD {
		return nil
	}
	return &model.AIBudgetAlert{
		ThresholdUSD: thresholdUSD,
		SpendUSD:     spendUSD,
		Message:      fmt.Sprintf("%s spend $%.4f reached the configured $%.4f threshold", providerName, spendUSD, thresholdUSD),
	}
}

func (s *Service) refreshLiteLLMWithToken(connectionID string, token ai.OAuthToken) {
	s.mu.RLock()
	state := s.providerByConnectionID(connectionID)
	baseURL := state.BaseURL
	thresholdUSD := state.BudgetThresholdUSD
	s.mu.RUnlock()
	usage, err := ai.FetchLiteLLMUsage(context.Background(), baseURL, token.AccessToken, thresholdUSD)
	s.mu.Lock()
	defer s.mu.Unlock()
	state = s.providerByConnectionID(connectionID)
	if err != nil {
		state.Status = model.AIProviderError
		state.Error = err.Error()
		s.upsertProvider(state)
		return
	}
	s.aiTokens[connectionID] = token
	state.Status = model.AIProviderReady
	state.Error = ""
	state.LoginFlow = nil
	state.Plan = usage.Plan
	state.Windows = usage.Windows
	state.FetchedAtMS = usage.FetchedAt
	state.BudgetAlert = budgetAlert(state.Name, usage.SpendUSD, thresholdUSD)
	s.upsertProvider(state)
}

func (s *Service) refreshOAuthProviderWithToken(connectionID string, token ai.OAuthToken, facade oauthProviderFacade) {
	nextToken, usage, err := facade.Refresh(context.Background(), token)
	if err != nil && ai.IsInvalidSessionError(err) {
		s.clearProviderSessionForInvalidAuth(connectionID)
		return
	}
	if nextToken != token && strings.TrimSpace(nextToken.AccessToken) != "" {
		_ = saveAIProviderToken(string(facade.strategy.ID()), connectionID, nextToken)
		s.mu.Lock()
		s.aiTokens[connectionID] = nextToken
		s.mu.Unlock()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	state := s.providerByConnectionID(connectionID)
	if err != nil {
		state.Status = model.AIProviderError
		state.Error = err.Error()
		s.upsertProvider(state)
		return
	}
	s.aiTokens[connectionID] = nextToken
	state.Status = model.AIProviderReady
	state.Error = ""
	state.LoginFlow = nil
	state.Plan = usage.Plan
	state.Windows = usage.Windows
	state.FetchedAtMS = usage.FetchedAt
	if usage.HasSpendUSD {
		state.BudgetAlert = budgetAlert(state.Name, usage.SpendUSD, state.BudgetThresholdUSD)
	} else {
		state.BudgetAlert = nil
	}
	s.upsertProvider(state)
}

func (s *Service) RefreshAIProviderUsage(connectionID string) error {
	connectionID = strings.TrimSpace(connectionID)
	s.mu.Lock()
	state := s.providerByConnectionID(connectionID)
	token := s.aiTokens[connectionID]
	if strings.TrimSpace(token.AccessToken) == "" {
		stored, err := loadAIProviderToken(string(state.ProviderID), connectionID)
		if err != nil || strings.TrimSpace(stored.AccessToken) == "" {
			s.mu.Unlock()
			return errors.New("provider not authenticated")
		}
		token = stored
		s.aiTokens[connectionID] = token
	}
	state.Status = model.AIProviderFetching
	state.Error = ""
	s.upsertProvider(state)
	s.mu.Unlock()
	switch state.ProviderID {
	case model.AIProviderCopilot:
		go s.refreshCopilotWithToken(connectionID, token.AccessToken)
	case model.AIProviderCodex, model.AIProviderClaude:
		facade, ok := newOAuthProviderFacade(state.ProviderID)
		if !ok {
			return errors.New("unsupported provider")
		}
		go s.refreshOAuthProviderWithToken(connectionID, token, facade)
	case model.AIProviderLiteLLM:
		go s.refreshLiteLLMWithToken(connectionID, token)
	default:
		return errors.New("unsupported provider")
	}
	return nil
}

func (s *Service) SignOutAIProvider(connectionID string) error {
	connectionID = strings.TrimSpace(connectionID)
	if connectionID == "" {
		return nil
	}
	s.mu.Lock()
	idx := s.providerIndexByConnectionID(connectionID)
	if idx < 0 {
		s.mu.Unlock()
		return nil
	}
	state := s.state.AIProviders[idx]
	if state.ProviderID == model.AIProviderCopilot {
		s.copilotPollSeqByID[connectionID]++
	}
	s.mu.Unlock()
	if err := deleteAIProviderToken(string(state.ProviderID), connectionID); err != nil {
		return err
	}
	connections := loadAIProviderConnections()
	filtered := make([]model.AIProviderConnection, 0, len(connections))
	for _, item := range connections {
		if item.ID != connectionID {
			filtered = append(filtered, item)
		}
	}
	if err := saveAIProviderConnections(filtered); err != nil {
		return err
	}
	s.mu.Lock()
	nextProviders := make([]model.AIProviderState, 0, len(s.state.AIProviders))
	for _, provider := range s.state.AIProviders {
		if provider.ID != connectionID {
			nextProviders = append(nextProviders, provider)
		}
	}
	s.state.AIProviders = nextProviders
	delete(s.aiTokens, connectionID)
	delete(s.oauthFlows, connectionID)
	delete(s.copilotPollSeqByID, connectionID)
	s.mu.Unlock()
	return nil
}

func (s *Service) SetCloseAction(action model.CloseAction) {
	s.mu.Lock()
	s.state.Settings.CloseAction = action
	next := s.state.Settings
	s.mu.Unlock()
	_ = storage.SaveSettings(next)
}

func (s *Service) SetLaunchAtLogin(enabled bool) error {
	if err := storage.SetLaunchAtLogin(enabled); err != nil {
		return err
	}
	s.mu.Lock()
	s.state.Settings.LaunchAtLogin = enabled
	next := s.state.Settings
	s.mu.Unlock()
	return storage.SaveSettings(next)
}
