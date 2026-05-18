package copilot

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"devtools-wails/internal/model"
)

var (
	HTTPClient   = &http.Client{Timeout: 15 * time.Second}
	GitHubAPIURL = "https://api.github.com"
)

type userQuotaResponse struct {
	CopilotPlan   string `json:"copilot_plan"`
	QuotaReset    string `json:"quota_reset_date"`
	QuotaSnapshot struct {
		Premium struct {
			Entitlement int  `json:"entitlement"`
			Remaining   int  `json:"remaining"`
			Unlimited   bool `json:"unlimited"`
		} `json:"premium_interactions"`
	} `json:"quota_snapshots"`
}

func ParseQuotaJSON(s string) (model.CopilotQuota, error) {
	var r userQuotaResponse
	if err := json.Unmarshal([]byte(s), &r); err != nil {
		return model.CopilotQuota{}, err
	}
	used := r.QuotaSnapshot.Premium.Entitlement - r.QuotaSnapshot.Premium.Remaining
	total := r.QuotaSnapshot.Premium.Entitlement
	if r.QuotaSnapshot.Premium.Unlimited {
		used, total = 0, -1
	}
	if r.CopilotPlan == "" {
		r.CopilotPlan = "unknown"
	}
	return model.CopilotQuota{Plan: r.CopilotPlan, PremiumUsed: used, PremiumTotal: total, PremiumUnlimited: r.QuotaSnapshot.Premium.Unlimited, ResetDateISO: r.QuotaReset, FetchedAtMS: time.Now().UnixMilli()}, nil
}
func QuotaWindow(q model.CopilotQuota) model.AIQuotaWindow {
	if q.PremiumUnlimited {
		return model.AIQuotaWindow{
			Key:              "premium_interactions",
			Label:            "Premium interactions",
			Total:            -1,
			Remaining:        -1,
			UsedPercent:      0,
			RemainingPercent: 100,
			Unlimited:        true,
			ResetAtISO:       strings.TrimSpace(q.ResetDateISO),
		}
	}
	total := float64(q.PremiumTotal)
	used := float64(q.PremiumUsed)
	if total <= 0 {
		return model.AIQuotaWindow{
			Key:        "premium_interactions",
			Label:      "Premium interactions",
			Used:       used,
			Total:      total,
			Unknown:    true,
			ResetAtISO: strings.TrimSpace(q.ResetDateISO),
		}
	}
	if used < 0 {
		used = 0
	}
	if used > total {
		used = total
	}
	usedPercent := (used / total) * 100
	return model.AIQuotaWindow{
		Key:              "premium_interactions",
		Label:            "Premium interactions",
		Used:             used,
		Total:            total,
		Remaining:        total - used,
		UsedPercent:      usedPercent,
		RemainingPercent: 100 - usedPercent,
		ResetAtISO:       strings.TrimSpace(q.ResetDateISO),
	}
}

func FetchQuota(ctx context.Context, token string) (model.CopilotQuota, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, GitHubAPIURL+"/copilot_internal/user", nil)
	if err != nil {
		return model.CopilotQuota{}, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "DevTools")
	req.Header.Set("Editor-Version", "vscode/1.99.0")
	req.Header.Set("Editor-Plugin-Version", "copilot-chat/0.26.7")
	resp, err := HTTPClient.Do(req)
	if err != nil {
		return model.CopilotQuota{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return model.CopilotQuota{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return model.CopilotQuota{}, ApiError{Status: resp.StatusCode, Body: string(body)}
	}
	return ParseQuotaJSON(string(body))
}

type ApiError struct {
	Status int
	Body   string
}

func (e ApiError) Error() string { return fmt.Sprintf("HTTP %d", e.Status) }
