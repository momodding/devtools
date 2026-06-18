package ai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"devtools-wails/internal/model"
)

var ClaudeUsageURL = "https://api.anthropic.com/api/oauth/usage"

type ClaudeUsageResult struct {
	Plan      string
	Windows   []model.AIQuotaWindow
	FetchedAt int64
}

func FetchClaudeUsage(ctx context.Context, token OAuthToken) (ClaudeUsageResult, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ClaudeUsageURL, nil)
	if err != nil {
		return ClaudeUsageResult{}, err
	}
	req.Header.Set("Authorization", "Bearer "+token.AccessToken)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "claude-code/1.0.0")
	req.Header.Set("anthropic-beta", "oauth-2025-04-20")
	resp, err := HTTPClient.Do(req)
	if err != nil {
		return ClaudeUsageResult{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return ClaudeUsageResult{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return ClaudeUsageResult{}, HTTPStatusError{
			Operation: "claude usage",
			Status:    resp.StatusCode,
			Body:      string(body),
		}
	}
	return ParseClaudeUsageJSON(body)
}

func ParseClaudeUsageJSON(data []byte) (ClaudeUsageResult, error) {
	var payload map[string]any
	if err := json.Unmarshal(data, &payload); err != nil {
		return ClaudeUsageResult{}, err
	}
	windows := make([]model.AIQuotaWindow, 0, 5)
	for key, label := range map[string]string{"five_hour": "Session (5h)", "seven_day": "Weekly"} {
		if raw, ok := payload[key].(map[string]any); ok {
			windows = append(windows, PercentWindow(key, label, parseNumber(raw["utilization"]), strings.TrimSpace(asString(raw["resets_at"]))))
		}
	}
	for key, raw := range payload {
		if !strings.HasPrefix(key, "seven_day_") {
			continue
		}
		obj, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		label := "Weekly " + strings.TrimPrefix(strings.ReplaceAll(key, "_", " "), "seven day ")
		label = strings.Title(label)
		windows = append(windows, PercentWindow(key, label, parseNumber(obj["utilization"]), strings.TrimSpace(asString(obj["resets_at"]))))
	}
	plan := strings.TrimSpace(asString(payload["plan"]))
	if plan == "" {
		plan = strings.TrimSpace(asString(payload["tier"]))
	}
	return ClaudeUsageResult{Plan: plan, Windows: windows, FetchedAt: time.Now().UnixMilli()}, nil
}
