package ai

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"devtools-wails/internal/model"
)

type LiteLLMUsageResult struct {
	Plan      string
	Windows   []model.AIQuotaWindow
	FetchedAt int64
	SpendUSD  float64
}

func NormalizeLiteLLMBaseURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("litellm base url is required")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	if !u.IsAbs() || u.Host == "" {
		return "", errors.New("litellm base url must be an absolute http or https url")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", errors.New("litellm base url must be an absolute http or https url")
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("litellm base url must not include query or fragment")
	}
	return strings.TrimRight(u.String(), "/"), nil
}

func FetchLiteLLMUsage(ctx context.Context, baseURL, apiKey string, thresholdUSD float64) (LiteLLMUsageResult, error) {
	normalizedBaseURL, err := NormalizeLiteLLMBaseURL(baseURL)
	if err != nil {
		return LiteLLMUsageResult{}, err
	}
	if strings.TrimSpace(apiKey) == "" {
		return LiteLLMUsageResult{}, errors.New("litellm api key is required")
	}
	endpoint, err := url.JoinPath(normalizedBaseURL, "key", "info")
	if err != nil {
		return LiteLLMUsageResult{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return LiteLLMUsageResult{}, err
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(apiKey))
	req.Header.Set("Accept", "application/json")
	resp, err := HTTPClient.Do(req)
	if err != nil {
		return LiteLLMUsageResult{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return LiteLLMUsageResult{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return LiteLLMUsageResult{}, HTTPStatusError{
			Operation: "litellm key info",
			Status:    resp.StatusCode,
			Body:      string(body),
		}
	}
	return ParseLiteLLMKeyInfoJSON(body, thresholdUSD)
}

func ParseLiteLLMKeyInfoJSON(data []byte, thresholdUSD float64) (LiteLLMUsageResult, error) {
	var payload map[string]any
	if err := json.Unmarshal(data, &payload); err != nil {
		return LiteLLMUsageResult{}, err
	}
	info, _ := payload["info"].(map[string]any)
	spendUSD := parseNumber(nil)
	if info != nil {
		spendUSD = parseNumber(info["spend"])
	}
	if spendUSD < 0 {
		spendUSD = 0
	}
	window := model.AIQuotaWindow{
		Key:       "litellm_spend_threshold",
		Label:     "LiteLLM Spend Threshold",
		Unit:      "usd",
		Used:      spendUSD,
		Total:     thresholdUSD,
		Remaining: maxFloat64(thresholdUSD-spendUSD, 0),
	}
	if thresholdUSD > 0 {
		window.UsedPercent = clampPct((spendUSD / thresholdUSD) * 100)
		window.RemainingPercent = clampPct(100 - window.UsedPercent)
	} else {
		window.Unknown = true
	}
	return LiteLLMUsageResult{
		Plan:      "LiteLLM",
		Windows:   []model.AIQuotaWindow{window},
		FetchedAt: time.Now().UnixMilli(),
		SpendUSD:  spendUSD,
	}, nil
}

func maxFloat64(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}
