package ai

import "testing"

func TestParseClaudeUsageJSON(t *testing.T) {
	payload := []byte(`{
		"plan":"max",
		"five_hour":{"utilization":40,"resets_at":"2026-06-01T01:00:00Z"},
		"seven_day":{"utilization":22,"resets_at":"2026-06-07T01:00:00Z"},
		"seven_day_sonnet":{"utilization":11,"resets_at":"2026-06-07T01:00:00Z"}
	}`)
	out, err := ParseClaudeUsageJSON(payload)
	if err != nil {
		t.Fatal(err)
	}
	if out.Plan != "max" || len(out.Windows) != 3 {
		t.Fatalf("unexpected result: %+v", out)
	}
	if out.Windows[0].UsedPercent <= 0 {
		t.Fatalf("expected utilization percent: %+v", out.Windows[0])
	}
}
