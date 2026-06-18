package ai

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"devtools-wails/internal/model"
)

var HTTPClient = &http.Client{Timeout: 20 * time.Second}
type HTTPStatusError struct {
	Operation string
	Status    int
	Body      string
}

func (e HTTPStatusError) Error() string {
	if body := strings.TrimSpace(e.Body); body != "" {
		return fmt.Sprintf("%s failed: HTTP %d: %s", e.Operation, e.Status, body)
	}
	return fmt.Sprintf("%s failed: HTTP %d", e.Operation, e.Status)
}


type OAuthToken struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token,omitempty"`
	TokenType    string `json:"token_type,omitempty"`
	Scope        string `json:"scope,omitempty"`
	ExpiryUnix   int64  `json:"expiry_unix,omitempty"`
	AccountID    string `json:"account_id,omitempty"`
}

type ProviderConfig struct {
	ID              model.AIProviderID
	Name            string
	ClientID        string
	AuthorizeURL    string
	TokenURL        string
	RedirectURI     string
	Scopes          []string
	CallbackHint    string
	AuthorizeParams map[string]string
}

var (
	CodexConfig = ProviderConfig{
		ID:              model.AIProviderCodex,
		Name:            "Codex",
		ClientID:        "app_EMoamEEZ73f0CkXaXp7hrann",
		AuthorizeURL:    "https://auth.openai.com/oauth/authorize",
		TokenURL:        "https://auth.openai.com/oauth/token",
		RedirectURI:     "http://localhost:1455/auth/callback",
		Scopes:          []string{"openid", "profile", "email", "offline_access", "api.connectors.read", "api.connectors.invoke"},
		CallbackHint:    "Paste the full redirected callback URL from your browser.",
		AuthorizeParams: map[string]string{"id_token_add_organizations": "true", "codex_cli_simplified_flow": "true", "originator": "omp_devtools"},
	}
	ClaudeConfig = ProviderConfig{
		ID:              model.AIProviderClaude,
		Name:            "Claude",
		ClientID:        "9d1c250a-e61b-44d9-88ed-5944d1962f5e",
		AuthorizeURL:    "https://claude.ai/oauth/authorize",
		TokenURL:        "https://console.anthropic.com/v1/oauth/token",
		RedirectURI:     "https://console.anthropic.com/oauth/code/callback",
		Scopes:          []string{"org:create_api_key", "user:profile", "user:inference", "user:sessions:claude_code", "user:mcp_servers"},
		CallbackHint:    "Paste the full callback URL or the code parameter from Claude callback page.",
		AuthorizeParams: map[string]string{"code": "true"},
	}
)

type PKCEFlow struct {
	State        string
	Verifier     string
	Challenge    string
	ChallengeMtd string
	AuthorizeURL string
}

func NewPKCEFlow(cfg ProviderConfig) (PKCEFlow, error) {
	state, err := randomURLSafe(24)
	if err != nil {
		return PKCEFlow{}, err
	}
	verifier, err := randomURLSafe(48)
	if err != nil {
		return PKCEFlow{}, err
	}
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	q := url.Values{}
	q.Set("response_type", "code")
	q.Set("client_id", cfg.ClientID)
	q.Set("redirect_uri", cfg.RedirectURI)
	q.Set("scope", strings.Join(cfg.Scopes, " "))
	q.Set("state", state)
	q.Set("code_challenge", challenge)
	q.Set("code_challenge_method", "S256")
	for k, v := range cfg.AuthorizeParams {
		q.Set(k, v)
	}
	startURL := cfg.AuthorizeURL + "?" + q.Encode()
	return PKCEFlow{State: state, Verifier: verifier, Challenge: challenge, ChallengeMtd: "S256", AuthorizeURL: startURL}, nil
}

func ParseCallbackCode(input string) (code, state string, err error) {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return "", "", errors.New("empty callback value")
	}
	trimmed = strings.Trim(trimmed, `"'`)
	if u := extractCallbackURL(trimmed); u != "" {
		return parseCodeFromURL(u)
	}
	if strings.Contains(trimmed, "code=") || strings.HasPrefix(trimmed, "?") || strings.HasPrefix(trimmed, "#") {
		return parseCodeFromParams(trimmed)
	}
	trimmed = strings.TrimPrefix(trimmed, "code:")
	trimmed = strings.TrimPrefix(trimmed, "code=")
	trimmed = strings.TrimPrefix(trimmed, "authentication code:")
	trimmed = strings.TrimPrefix(trimmed, "authorization code:")
	trimmed = strings.TrimSpace(trimmed)
	if idx := strings.IndexAny(trimmed, "#&"); idx > 0 {
		trimmed = strings.TrimSpace(trimmed[:idx])
	}
	if trimmed == "" {
		return "", "", errors.New("missing code parameter")
	}
	return trimmed, "", nil
}
func extractCallbackURL(input string) string {
	if strings.HasPrefix(input, "http://") || strings.HasPrefix(input, "https://") {
		return input
	}
	idx := strings.Index(input, "http://")
	if idx < 0 {
		idx = strings.Index(input, "https://")
	}
	if idx < 0 {
		return ""
	}
	urlText := strings.TrimSpace(input[idx:])
	if end := strings.IndexAny(urlText, " \n\t"); end >= 0 {
		urlText = urlText[:end]
	}
	return strings.Trim(urlText, `"'`)
}

func parseCodeFromURL(raw string) (code, state string, err error) {
	u, parseErr := url.Parse(raw)
	if parseErr != nil {
		return "", "", parseErr
	}
	code = strings.TrimSpace(u.Query().Get("code"))
	state = strings.TrimSpace(u.Query().Get("state"))
	if code == "" && u.Fragment != "" {
		fv, _ := url.ParseQuery(strings.TrimPrefix(u.Fragment, "#"))
		code = strings.TrimSpace(fv.Get("code"))
		if state == "" {
			state = strings.TrimSpace(fv.Get("state"))
		}
	}
	if code == "" {
		return "", "", errors.New("missing code parameter")
	}
	return code, state, nil
}

func parseCodeFromParams(raw string) (code, state string, err error) {
	trimmed := strings.TrimSpace(raw)
	trimmed = strings.TrimPrefix(trimmed, "?")
	trimmed = strings.TrimPrefix(trimmed, "#")
	values, parseErr := url.ParseQuery(trimmed)
	if parseErr != nil {
		return "", "", parseErr
	}
	code = strings.TrimSpace(values.Get("code"))
	state = strings.TrimSpace(values.Get("state"))
	if code == "" {
		return "", "", errors.New("missing code parameter")
	}
	return code, state, nil
}

func ExchangeCode(ctx context.Context, cfg ProviderConfig, code, verifier, state string) (OAuthToken, error) {
	code = strings.TrimSpace(code)
	if cfg.ID == model.AIProviderClaude {
		payload := map[string]string{"grant_type": "authorization_code", "client_id": cfg.ClientID, "redirect_uri": cfg.RedirectURI, "code": code, "code_verifier": verifier, "state": state}
		reqBody, err := json.Marshal(payload)
		if err != nil {
			return OAuthToken{}, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.TokenURL, strings.NewReader(string(reqBody)))
		if err != nil {
			return OAuthToken{}, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/plain, */*")
		req.Header.Set("Origin", "https://claude.ai")
		req.Header.Set("Referer", "https://claude.ai/")
		resp, err := HTTPClient.Do(req)
		if err != nil {
			return OAuthToken{}, err
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			return OAuthToken{}, err
		}
		if resp.StatusCode < 200 || resp.StatusCode > 299 {
			return OAuthToken{}, fmt.Errorf("claude oauth exchange failed: HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
		}
		return parseOAuthTokenResponse(body)
	}
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("client_id", cfg.ClientID)
	form.Set("redirect_uri", cfg.RedirectURI)
	form.Set("code", code)
	form.Set("code_verifier", verifier)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return OAuthToken{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := HTTPClient.Do(req)
	if err != nil {
		return OAuthToken{}, err
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(resp.Body)
	if err != nil {
		return OAuthToken{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return OAuthToken{}, fmt.Errorf("oauth exchange failed: HTTP %d", resp.StatusCode)
	}
	return parseOAuthTokenResponse(payload)
}

func parseOAuthTokenResponse(payload []byte) (OAuthToken, error) {
	var body struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		TokenType    string `json:"token_type"`
		Scope        string `json:"scope"`
		ExpiresIn    int64  `json:"expires_in"`
	}
	if err := json.Unmarshal(payload, &body); err != nil {
		return OAuthToken{}, err
	}
	if body.AccessToken == "" {
		return OAuthToken{}, errors.New("oauth exchange response missing access token")
	}
	tok := OAuthToken{AccessToken: body.AccessToken, RefreshToken: body.RefreshToken, TokenType: body.TokenType, Scope: body.Scope}
	if body.ExpiresIn > 0 {
		tok.ExpiryUnix = time.Now().Add(time.Duration(body.ExpiresIn) * time.Second).Unix()
	}
	return tok, nil
}

func RefreshToken(ctx context.Context, cfg ProviderConfig, token OAuthToken) (OAuthToken, error) {
	if strings.TrimSpace(token.RefreshToken) == "" {
		return token, nil
	}
	form := url.Values{}
	form.Set("grant_type", "refresh_token")
	form.Set("client_id", cfg.ClientID)
	form.Set("refresh_token", token.RefreshToken)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return OAuthToken{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := HTTPClient.Do(req)
	if err != nil {
		return OAuthToken{}, err
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(resp.Body)
	if err != nil {
		return OAuthToken{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return OAuthToken{}, HTTPStatusError{
			Operation: "oauth refresh",
			Status:    resp.StatusCode,
			Body:      string(payload),
		}
	}
	var body struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		TokenType    string `json:"token_type"`
		Scope        string `json:"scope"`
		ExpiresIn    int64  `json:"expires_in"`
	}
	if err = json.Unmarshal(payload, &body); err != nil {
		return OAuthToken{}, err
	}
	if body.AccessToken == "" {
		return OAuthToken{}, errors.New("oauth refresh response missing access token")
	}
	next := token
	next.AccessToken = body.AccessToken
	if body.RefreshToken != "" {
		next.RefreshToken = body.RefreshToken
	}
	if body.TokenType != "" {
		next.TokenType = body.TokenType
	}
	if body.Scope != "" {
		next.Scope = body.Scope
	}
	if body.ExpiresIn > 0 {
		next.ExpiryUnix = time.Now().Add(time.Duration(body.ExpiresIn) * time.Second).Unix()
	}
	return next, nil
}
func IsInvalidSessionError(err error) bool {
	if err == nil {
		return false
	}
	var statusErr HTTPStatusError
	if errors.As(err, &statusErr) {
		if statusErr.Status == http.StatusUnauthorized || statusErr.Status == http.StatusForbidden {
			return true
		}
		if statusErr.Operation == "oauth refresh" && statusErr.Status == http.StatusBadRequest {
			body := strings.ToLower(statusErr.Body)
			if strings.Contains(body, "invalid_grant") || strings.Contains(body, "invalid refresh token") {
				return true
			}
		}
	}
	return false
}


func NormalizeWindow(key, label string, used, total float64, resetAt string, unlimited bool) model.AIQuotaWindow {
	w := model.AIQuotaWindow{Key: key, Label: label, ResetAtISO: strings.TrimSpace(resetAt), Unlimited: unlimited}
	if unlimited {
		w.Total = -1
		w.Used = 0
		w.Remaining = -1
		w.UsedPercent = 0
		w.RemainingPercent = 100
		return w
	}
	if total <= 0 {
		w.Unknown = true
		w.Used = used
		return w
	}
	if used < 0 {
		used = 0
	}
	if used > total {
		used = total
	}
	remaining := total - used
	usedPct := (used / total) * 100
	w.Used = used
	w.Total = total
	w.Remaining = remaining
	w.UsedPercent = clampPct(usedPct)
	w.RemainingPercent = clampPct(100 - usedPct)
	return w
}

func PercentWindow(key, label string, usedPercent float64, resetAt string) model.AIQuotaWindow {
	usedPercent = clampPct(usedPercent)
	return model.AIQuotaWindow{
		Key:              key,
		Label:            label,
		Used:             usedPercent,
		Total:            100,
		Remaining:        100 - usedPercent,
		UsedPercent:      usedPercent,
		RemainingPercent: 100 - usedPercent,
		ResetAtISO:       strings.TrimSpace(resetAt),
	}
}

func clampPct(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return math.Round(v*100) / 100
}

func randomURLSafe(byteLen int) (string, error) {
	buf := make([]byte, byteLen)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func parseNumber(v any) float64 {
	switch t := v.(type) {
	case float64:
		return t
	case int:
		return float64(t)
	case int64:
		return float64(t)
	case json.Number:
		x, _ := t.Float64()
		return x
	case string:
		x, _ := strconv.ParseFloat(strings.TrimSpace(t), 64)
		return x
	default:
		return 0
	}
}
