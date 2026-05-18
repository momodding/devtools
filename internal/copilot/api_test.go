package copilot

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"devtools-wails/internal/model"
)

func TestParseQuotaJSON(t *testing.T) {
	q, err := ParseQuotaJSON(`{"copilot_plan":"individual_pro","quota_reset_date":"2026-06-01","quota_snapshots":{"premium_interactions":{"entitlement":300,"remaining":250,"unlimited":false}}}`)
	if err != nil {
		t.Fatal(err)
	}
	if q.Plan != "individual_pro" || q.PremiumUsed != 50 || q.PremiumTotal != 300 {
		t.Fatalf("unexpected %+v", q)
	}
}

func TestFetchQuota(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/copilot_internal/user" {
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer tok" {
			t.Fatalf("auth header: %s", got)
		}
		_, _ = w.Write([]byte(`{"copilot_plan":"individual","quota_reset_date":"2026-06-01","quota_snapshots":{"premium_interactions":{"entitlement":100,"remaining":90,"unlimited":false}}}`))
	}))
	defer ts.Close()
	old := GitHubAPIURL
	GitHubAPIURL = ts.URL
	defer func() { GitHubAPIURL = old }()

	q, err := FetchQuota(context.Background(), "tok")
	if err != nil {
		t.Fatal(err)
	}
	if q.PremiumUsed != 10 || q.PremiumTotal != 100 {
		t.Fatalf("unexpected quota %+v", q)
	}
}

func TestFetchQuota401(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer ts.Close()
	old := GitHubAPIURL
	GitHubAPIURL = ts.URL
	defer func() { GitHubAPIURL = old }()

	_, err := FetchQuota(context.Background(), "tok")
	apiErr, ok := err.(ApiError)
	if !ok || apiErr.Status != http.StatusUnauthorized {
		t.Fatalf("expected 401 ApiError, got %#v", err)
	}
}

func TestHandlePollResponse(t *testing.T) {
	if r := HandlePollResponse("slow_down", "", 1000); r.NextIntervalMS != 6000 {
		t.Fatalf("bad slow_down: %+v", r)
	}
	if r := HandlePollResponse("", "tok", 1000); r.Kind != PollSuccess {
		t.Fatalf("bad success")
	}
}
func TestQuotaWindowDerivation(t *testing.T) {
	q := parseQuotaMust(`{"copilot_plan":"individual_pro","quota_reset_date":"2026-06-01","quota_snapshots":{"premium_interactions":{"entitlement":300,"remaining":250,"unlimited":false}}}`)
	w := QuotaWindow(q)
	if w.Remaining != 250 || w.ResetAtISO != "2026-06-01" {
		t.Fatalf("unexpected window %+v", w)
	}
	if w.UsedPercent < 16.66 || w.UsedPercent > 16.67 {
		t.Fatalf("unexpected percent %f", w.UsedPercent)
	}
}

func TestQuotaWindowUnlimited(t *testing.T) {
	w := QuotaWindow(model.CopilotQuota{PremiumUnlimited: true, ResetDateISO: "2026-06-01"})
	if !w.Unlimited || w.RemainingPercent != 100 {
		t.Fatalf("unexpected unlimited window %+v", w)
	}
}

func parseQuotaMust(input string) model.CopilotQuota {
	q, err := ParseQuotaJSON(input)
	if err != nil {
		panic(err)
	}
	return q
}
