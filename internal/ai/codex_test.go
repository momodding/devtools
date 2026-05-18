package ai

import "testing"

func TestParseCodexUsageJSON(t *testing.T) {
	payload := []byte(`{
		"plan_name":"pro",
		"rate_limit":{
			"primary_window":{"used_percent":25,"resets_at":"2026-06-01T00:00:00Z"},
			"secondary_window":{"utilization":55,"resets_in_seconds":3600}
		},
		"code_review_rate_limit":{
			"primary_window":{"used_percent":10,"reset_at_unix":1780000000}
		}
	}`)
	out, err := ParseCodexUsageJSON(payload)
	if err != nil {
		t.Fatal(err)
	}
	if out.Plan != "pro" || len(out.Windows) != 3 {
		t.Fatalf("unexpected parse: %+v", out)
	}
	if out.Windows[0].UsedPercent != 25 {
		t.Fatalf("expected percent window: %+v", out.Windows[0])
	}
	if out.Windows[1].ResetAtISO == "" || out.Windows[2].ResetAtISO == "" {
		t.Fatalf("expected reset timestamps: %+v", out.Windows)
	}
}
