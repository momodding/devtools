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

var CodexUsageURL = "https://chatgpt.com/backend-api/wham/usage"

type CodexUsageResult struct {
	Plan      string
	Windows   []model.AIQuotaWindow
	FetchedAt int64
}

func FetchCodexUsage(ctx context.Context, token OAuthToken) (CodexUsageResult, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, CodexUsageURL, nil)
	if err != nil {
		return CodexUsageResult{}, err
	}
	req.Header.Set("Authorization", "Bearer "+token.AccessToken)
	req.Header.Set("Accept", "application/json")
	if token.AccountID != "" {
		req.Header.Set("chatgpt-account-id", token.AccountID)
	}
	resp, err := HTTPClient.Do(req)
	if err != nil {
		return CodexUsageResult{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return CodexUsageResult{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return CodexUsageResult{}, HTTPStatusError{
			Operation: "codex usage",
			Status:    resp.StatusCode,
			Body:      string(body),
		}
	}
	return ParseCodexUsageJSON(body)
}

func ParseCodexUsageJSON(data []byte) (CodexUsageResult, error) {
	var payload map[string]any
	if err := json.Unmarshal(data, &payload); err != nil {
		return CodexUsageResult{}, err
	}
	windows := make([]model.AIQuotaWindow, 0, 3)
	if rateLimit, ok := payload["rate_limit"].(map[string]any); ok {
		if p, ok := rateLimit["primary_window"].(map[string]any); ok {
			if w, ok := parseCodexWindow("primary_window", "Session (5h)", p); ok {
				windows = append(windows, w)
			}
		}
		if s, ok := rateLimit["secondary_window"].(map[string]any); ok {
			if w, ok := parseCodexWindow("secondary_window", "Weekly", s); ok {
				windows = append(windows, w)
			}
		}
	}
	if review, ok := payload["code_review_rate_limit"].(map[string]any); ok {
		if p, ok := review["primary_window"].(map[string]any); ok {
			if w, ok := parseCodexWindow("code_review_primary_window", "Code review (5h)", p); ok {
				windows = append(windows, w)
			}
		}
	}
	plan := strings.TrimSpace(asString(payload["plan_name"]))
	if plan == "" {
		plan = strings.TrimSpace(asString(payload["plan"]))
	}
	return CodexUsageResult{Plan: plan, Windows: windows, FetchedAt: time.Now().UnixMilli()}, nil
}

func parseCodexWindow(key, label string, payload map[string]any) (model.AIQuotaWindow, bool) {
	if util := parseNumber(payload["used_percent"]); util > 0 || payload["used_percent"] != nil {
		return PercentWindow(key, label, util, pickReset(payload)), true
	}
	if util := parseNumber(payload["utilization"]); util > 0 || payload["utilization"] != nil {
		return PercentWindow(key, label, util, pickReset(payload)), true
	}
	total := parseNumber(payload["total"])
	used := parseNumber(payload["used"])
	if total > 0 {
		return NormalizeWindow(key, label, used, total, pickReset(payload), false), true
	}
	return model.AIQuotaWindow{}, false
}

func pickReset(payload map[string]any) string {
	if iso := strings.TrimSpace(asString(payload["resets_at"])); iso != "" {
		return iso
	}
	if iso := strings.TrimSpace(asString(payload["reset_at"])); iso != "" {
		return iso
	}
	if ts := int64(parseNumber(payload["reset_at_unix"])); ts > 0 {
		return time.Unix(ts, 0).UTC().Format(time.RFC3339)
	}
	if secs := int64(parseNumber(payload["resets_in_seconds"])); secs > 0 {
		return time.Now().Add(time.Duration(secs) * time.Second).UTC().Format(time.RFC3339)
	}
	return ""
}

func asString(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case json.Number:
		return t.String()
	default:
		return ""
	}
}
