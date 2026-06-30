package model

type Algorithm string

const (
	SHA1   Algorithm = "SHA1"
	SHA256 Algorithm = "SHA256"
	SHA512 Algorithm = "SHA512"
)

type TotpAccount struct {
	ID        string    `json:"id"`
	Issuer    string    `json:"issuer"`
	Label     string    `json:"label"`
	Algorithm Algorithm `json:"algorithm"`
	Digits    int       `json:"digits"`
	Period    int       `json:"period"`
}

type Terminal string

const (
	TerminalApp Terminal = "TERMINAL_APP"
	ITerm2      Terminal = "ITERM2"
	Warp        Terminal = "WARP"
	Ghostty     Terminal = "GHOSTTY"
	Alacritty   Terminal = "ALACRITTY"
	Kitty       Terminal = "KITTY"
)

type SshConfig struct {
	ID                 string   `json:"id"`
	Name               string   `json:"name"`
	Host               string   `json:"host"`
	User               string   `json:"user"`
	Port               int      `json:"port"`
	Password           string   `json:"password"`
	IdentityFile       string   `json:"identityFile"`
	IdentityPassphrase string   `json:"identityPassphrase"`
	ExtraArgs          string   `json:"extraArgs"`
	Terminal           Terminal `json:"terminal"`
}

type SshRuntimeStatus struct {
	Ready       bool     `json:"ready"`
	Missing     []string `json:"missing"`
	InstallHint string   `json:"installHint"`
}

type CopilotQuota struct {
	Plan             string `json:"plan"`
	PremiumUsed      int    `json:"premiumUsed"`
	PremiumTotal     int    `json:"premiumTotal"`
	PremiumUnlimited bool   `json:"premiumUnlimited"`
	ResetDateISO     string `json:"resetDateIso"`
	FetchedAtMS      int64  `json:"fetchedAtMs"`
}

type AIProviderID string

const (
	AIProviderCopilot AIProviderID = "copilot"
	AIProviderCodex   AIProviderID = "codex"
	AIProviderClaude  AIProviderID = "claude"
	AIProviderLiteLLM AIProviderID = "litellm"
)

type AIProviderStatus string

const (
	AIProviderSignedOut AIProviderStatus = "SIGNED_OUT"
	AIProviderStarting  AIProviderStatus = "STARTING_LOGIN"
	AIProviderAwaiting  AIProviderStatus = "AWAITING_AUTH"
	AIProviderFetching  AIProviderStatus = "FETCHING_USAGE"
	AIProviderReady     AIProviderStatus = "READY"
	AIProviderError     AIProviderStatus = "ERROR"
)

type AIProviderLoginMethod string

const (
	AIProviderLoginDevice AIProviderLoginMethod = "DEVICE_CODE"
	AIProviderLoginOAuth  AIProviderLoginMethod = "OAUTH_CODE_PKCE"
	AIProviderLoginAPIKey AIProviderLoginMethod = "API_KEY"
)

type AIProviderLoginFlow struct {
	Method                  AIProviderLoginMethod `json:"method"`
	StartURL                string                `json:"startUrl,omitempty"`
	UserCode                string                `json:"userCode,omitempty"`
	VerificationURI         string                `json:"verificationUri,omitempty"`
	VerificationURIComplete string                `json:"verificationUriComplete,omitempty"`
	CallbackHint            string                `json:"callbackHint,omitempty"`
	ExpiresAtMS             int64                 `json:"expiresAtMs,omitempty"`
	IntervalMS              int64                 `json:"intervalMs,omitempty"`
	State                   string                `json:"state,omitempty"`
}

type AIQuotaWindow struct {
	Key              string  `json:"key"`
	Label            string  `json:"label"`
	Unit             string  `json:"unit,omitempty"`
	Used             float64 `json:"used"`
	Total            float64 `json:"total"`
	Remaining        float64 `json:"remaining"`
	UsedPercent      float64 `json:"usedPercent"`
	RemainingPercent float64 `json:"remainingPercent"`
	ResetAtISO       string  `json:"resetAtIso,omitempty"`
	Unlimited        bool    `json:"unlimited"`
	Unknown          bool    `json:"unknown"`
}

type AIBudgetAlert struct {
	ThresholdUSD float64 `json:"thresholdUsd"`
	SpendUSD     float64 `json:"spendUsd"`
	Message      string  `json:"message"`
}

type AIProviderState struct {
	ID                 string               `json:"id"`
	ProviderID         AIProviderID         `json:"providerId"`
	Name               string               `json:"name"`
	Plan               string               `json:"plan,omitempty"`
	Status             AIProviderStatus     `json:"status"`
	LoginFlow          *AIProviderLoginFlow `json:"loginFlow,omitempty"`
	Windows            []AIQuotaWindow      `json:"windows,omitempty"`
	FetchedAtMS        int64                `json:"fetchedAtMs,omitempty"`
	Error              string               `json:"error,omitempty"`
	BaseURL            string               `json:"baseUrl,omitempty"`
	BudgetThresholdUSD float64              `json:"budgetThresholdUsd,omitempty"`
	BudgetAlert        *AIBudgetAlert       `json:"budgetAlert,omitempty"`
}
type AISupportedProvider struct {
	ID          AIProviderID          `json:"id"`
	Name        string                `json:"name"`
	LoginMethod AIProviderLoginMethod `json:"loginMethod"`
}
type AIProviderConnection struct {
	ID                 string       `json:"id"`
	ProviderID         AIProviderID `json:"providerId"`
	Name               string       `json:"name"`
	CreatedAt          int64        `json:"createdAtMs"`
	BaseURL            string       `json:"baseUrl,omitempty"`
	BudgetThresholdUSD float64      `json:"budgetThresholdUsd,omitempty"`
}

type CopilotStateStatus string

const (
	CopilotSignedOut CopilotStateStatus = "SIGNED_OUT"
	CopilotStarting  CopilotStateStatus = "STARTING_LOGIN"
	CopilotAwaiting  CopilotStateStatus = "AWAITING_AUTH"
	CopilotFetching  CopilotStateStatus = "FETCHING_QUOTA"
	CopilotReady     CopilotStateStatus = "READY"
	CopilotError     CopilotStateStatus = "ERROR"
)

type CopilotDeviceFlow struct {
	UserCode        string `json:"userCode"`
	VerificationURI string `json:"verificationUri"`
	ExpiresAtMS     int64  `json:"expiresAtMs"`
	IntervalMS      int64  `json:"intervalMs"`
}

type CopilotState struct {
	Status CopilotStateStatus `json:"status"`
	Flow   *CopilotDeviceFlow `json:"flow,omitempty"`
	Quota  *CopilotQuota      `json:"quota,omitempty"`
	Error  string             `json:"error,omitempty"`
}

type CloseAction string

const (
	HideToMenubar CloseAction = "HIDE_TO_MENUBAR"
	QuitApp       CloseAction = "QUIT"
)

type AppSettings struct {
	LaunchAtLogin bool        `json:"launchAtLogin"`
	CloseAction   CloseAction `json:"closeAction"`
}
