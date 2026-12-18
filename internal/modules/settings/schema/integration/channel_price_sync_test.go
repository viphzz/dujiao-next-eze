package settingsintegration

import (
	"testing"

	"github.com/dujiao-next/internal/shared/jsonmap"
)

func TestChannelPriceSyncConfigNormalizeAndDecode(t *testing.T) {
	raw := jsonmap.JSON{
		"enabled":              true,
		"interval_hours":       float64(999),
		"fixed_cost_add":       float64(-3),
		"safety_guard_enabled": true,
		"max_change_percent":   float64(0),
		"min_diff_amount":      float64(5),
		"notify_feishu":        true,
		"last_sync_at":         " 2026-12-18T14:00:00+08:00 ",
		"rules": []interface{}{
			map[string]interface{}{
				"product_id":     float64(1),
				"sku_id":         float64(2),
				"enabled":        true,
				"provider":       "OPENAI",
				"country":        "eg",
				"plan_key":       " go ",
				"tax_mode":       "unknown",
				"markup_percent": float64(30),
				"round_step":     float64(1),
			},
			map[string]interface{}{
				"product_id":     float64(1),
				"sku_id":         float64(2), // duplicate sku_id should be ignored
				"enabled":        true,
				"provider":       "openai",
				"country":        "PH",
				"plan_key":       "go",
				"markup_percent": float64(999),
				"round_step":     float64(7),
			},
		},
	}

	got := DecodeChannelPriceSyncConfig(raw, DefaultChannelPriceSyncConfig())
	if !got.Enabled {
		t.Fatalf("expected enabled true")
	}
	if got.IntervalHours != 168 {
		t.Fatalf("expected interval_hours clamped to 168, got %d", got.IntervalHours)
	}
	if got.FixedCostAdd != 0 {
		t.Fatalf("expected fixed_cost_add clamped to 0, got %v", got.FixedCostAdd)
	}
	if got.MaxChangePercent != 25 {
		t.Fatalf("expected max_change_percent fallback 25, got %v", got.MaxChangePercent)
	}
	if got.MinDiffPercent != 2 {
		t.Fatalf("expected missing min_diff_percent fallback 2, got %v", got.MinDiffPercent)
	}
	if got.LastSyncAt != "2026-12-18T14:00:00+08:00" {
		t.Fatalf("unexpected last_sync_at: %q", got.LastSyncAt)
	}
	if len(got.Rules) != 1 {
		t.Fatalf("expected deduplicated 1 rule, got %d", len(got.Rules))
	}
	r := got.Rules[0]
	if r.Provider != "openai" || r.Country != "EG" || r.PlanKey != "go" || r.TaxMode != "exclusive" || r.RoundStep != 1 {
		t.Fatalf("unexpected normalized rule: %+v", r)
	}

	// Explicit min_diff_percent=0 should be respected and out-of-range clamped to 50.
	explicitZero := DecodeChannelPriceSyncConfig(jsonmap.JSON{
		"min_diff_percent": float64(0),
	}, DefaultChannelPriceSyncConfig())
	if explicitZero.MinDiffPercent != 0 {
		t.Fatalf("expected explicit min_diff_percent 0 preserved, got %v", explicitZero.MinDiffPercent)
	}
	clampedPct := DecodeChannelPriceSyncConfig(jsonmap.JSON{
		"min_diff_percent": float64(99),
	}, DefaultChannelPriceSyncConfig())
	if clampedPct.MinDiffPercent != 50 {
		t.Fatalf("expected min_diff_percent clamped to 50, got %v", clampedPct.MinDiffPercent)
	}
}
