package settingsintegration

import (
	"encoding/json"
	"strings"

	"github.com/dujiao-next/internal/shared/jsonmap"
)

const (
	channelPriceSyncIntervalDefaultHours = 6
	channelPriceSyncIntervalMinHours     = 1
	channelPriceSyncIntervalMaxHours     = 168

	channelPriceSyncFixedCostDefault      = 5.0
	channelPriceSyncFixedCostMax          = 10000.0
	channelPriceSyncMaxChangeDefault      = 25.0
	channelPriceSyncMaxChangeMin          = 1.0
	channelPriceSyncMaxChangeMax          = 100.0
	channelPriceSyncMinDiffDefault        = 2.0
	channelPriceSyncMinDiffMax            = 1000.0
	channelPriceSyncMinDiffPercentDefault = 2.0
	channelPriceSyncMinDiffPercentMax     = 50.0
	channelPriceSyncMarkupMax             = 500.0
	channelPriceSyncRoundStepDefault      = 5
	channelPriceSyncTaxModeExclusive      = "exclusive"
	channelPriceSyncTaxModeInclusive      = "inclusive"
)

var allowedChannelPriceProviders = map[string]struct{}{
	"openai": {},
	"claude": {},
	"grok":   {},
	"gemini": {},
}

// ChannelPriceSyncRule 描述单个本地 SKU 与 prices.easysub.site 渠道套餐的调价映射规则。
type ChannelPriceSyncRule struct {
	ProductID     uint    `json:"product_id"`
	SKUID         uint    `json:"sku_id"`
	SKUCode       string  `json:"sku_code,omitempty"`
	Enabled       bool    `json:"enabled"`
	Provider      string  `json:"provider"`
	Country       string  `json:"country"`
	PlanKey       string  `json:"plan_key"`
	TaxMode       string  `json:"tax_mode"`
	MarkupPercent float64 `json:"markup_percent"`
	RoundStep     int     `json:"round_step"`
}

// ChannelPriceSyncConfig 描述直冲渠道自动调价全局配置与规则列表。
type ChannelPriceSyncConfig struct {
	Enabled            bool                   `json:"enabled"`
	IntervalHours      int                    `json:"interval_hours"`
	FixedCostAdd       float64                `json:"fixed_cost_add"`
	SafetyGuardEnabled bool                   `json:"safety_guard_enabled"`
	MaxChangePercent   float64                `json:"max_change_percent"`
	MinDiffAmount      float64                `json:"min_diff_amount"`
	MinDiffPercent     float64                `json:"min_diff_percent"`
	NotifyFeishu       bool                   `json:"notify_feishu"`
	LastSyncAt         string                 `json:"last_sync_at"`
	Rules              []ChannelPriceSyncRule `json:"rules"`
}

// DefaultChannelPriceSyncConfig 返回安全的默认直冲渠道调价配置。
func DefaultChannelPriceSyncConfig() ChannelPriceSyncConfig {
	return ChannelPriceSyncConfig{
		Enabled:            false,
		IntervalHours:      channelPriceSyncIntervalDefaultHours,
		FixedCostAdd:       channelPriceSyncFixedCostDefault,
		SafetyGuardEnabled: true,
		MaxChangePercent:   channelPriceSyncMaxChangeDefault,
		MinDiffAmount:      channelPriceSyncMinDiffDefault,
		MinDiffPercent:     channelPriceSyncMinDiffPercentDefault,
		NotifyFeishu:       true,
		LastSyncAt:         "",
		Rules:              []ChannelPriceSyncRule{},
	}
}

// NormalizeChannelPriceSyncRule 归一化单条 SKU 调价规则。
func NormalizeChannelPriceSyncRule(rule ChannelPriceSyncRule) ChannelPriceSyncRule {
	rule.SKUCode = strings.TrimSpace(rule.SKUCode)
	rule.Provider = strings.ToLower(strings.TrimSpace(rule.Provider))
	if _, ok := allowedChannelPriceProviders[rule.Provider]; !ok {
		rule.Provider = "openai"
	}
	rule.Country = strings.ToUpper(strings.TrimSpace(rule.Country))
	if len(rule.Country) != 2 {
		if rule.Provider == "claude" {
			rule.Country = "US"
		} else {
			rule.Country = "US"
		}
	}
	rule.PlanKey = strings.TrimSpace(rule.PlanKey)
	rule.TaxMode = strings.ToLower(strings.TrimSpace(rule.TaxMode))
	if rule.TaxMode != channelPriceSyncTaxModeInclusive {
		rule.TaxMode = channelPriceSyncTaxModeExclusive
	}
	if rule.MarkupPercent < 0 {
		rule.MarkupPercent = 0
	}
	if rule.MarkupPercent > channelPriceSyncMarkupMax {
		rule.MarkupPercent = channelPriceSyncMarkupMax
	}
	switch rule.RoundStep {
	case 1, 5, 10:
	default:
		rule.RoundStep = channelPriceSyncRoundStepDefault
	}
	return rule
}

// NormalizeChannelPriceSyncConfig 归一化渠道调价配置并做边界裁剪与规则去重。
func NormalizeChannelPriceSyncConfig(cfg ChannelPriceSyncConfig) ChannelPriceSyncConfig {
	if cfg.IntervalHours < channelPriceSyncIntervalMinHours {
		cfg.IntervalHours = channelPriceSyncIntervalDefaultHours
	}
	if cfg.IntervalHours > channelPriceSyncIntervalMaxHours {
		cfg.IntervalHours = channelPriceSyncIntervalMaxHours
	}
	if cfg.FixedCostAdd < 0 {
		cfg.FixedCostAdd = 0
	}
	if cfg.FixedCostAdd > channelPriceSyncFixedCostMax {
		cfg.FixedCostAdd = channelPriceSyncFixedCostMax
	}
	if cfg.MaxChangePercent < channelPriceSyncMaxChangeMin {
		cfg.MaxChangePercent = channelPriceSyncMaxChangeDefault
	}
	if cfg.MaxChangePercent > channelPriceSyncMaxChangeMax {
		cfg.MaxChangePercent = channelPriceSyncMaxChangeMax
	}
	if cfg.MinDiffAmount < 0 {
		cfg.MinDiffAmount = 0
	}
	if cfg.MinDiffAmount > channelPriceSyncMinDiffMax {
		cfg.MinDiffAmount = channelPriceSyncMinDiffMax
	}
	if cfg.MinDiffPercent < 0 {
		cfg.MinDiffPercent = 0
	}
	if cfg.MinDiffPercent > channelPriceSyncMinDiffPercentMax {
		cfg.MinDiffPercent = channelPriceSyncMinDiffPercentMax
	}
	cfg.LastSyncAt = strings.TrimSpace(cfg.LastSyncAt)

	cleanRules := make([]ChannelPriceSyncRule, 0, len(cfg.Rules))
	seenSKUs := make(map[uint]struct{}, len(cfg.Rules))
	for _, rawRule := range cfg.Rules {
		normalized := NormalizeChannelPriceSyncRule(rawRule)
		if normalized.SKUID == 0 || normalized.ProductID == 0 || normalized.PlanKey == "" {
			continue
		}
		if _, exists := seenSKUs[normalized.SKUID]; exists {
			continue
		}
		seenSKUs[normalized.SKUID] = struct{}{}
		cleanRules = append(cleanRules, normalized)
	}
	cfg.Rules = cleanRules
	return cfg
}

// DecodeChannelPriceSyncConfig 从持久化 JSON 解码并归一化配置。
func DecodeChannelPriceSyncConfig(raw jsonmap.JSON, fallback ChannelPriceSyncConfig) ChannelPriceSyncConfig {
	result := NormalizeChannelPriceSyncConfig(fallback)
	if len(raw) == 0 {
		return result
	}
	data, err := json.Marshal(raw)
	if err != nil {
		return result
	}
	var decoded ChannelPriceSyncConfig
	if err := json.Unmarshal(data, &decoded); err != nil {
		return result
	}
	if _, ok := raw["min_diff_amount"]; !ok {
		decoded.MinDiffAmount = result.MinDiffAmount
	}
	if _, ok := raw["min_diff_percent"]; !ok {
		decoded.MinDiffPercent = result.MinDiffPercent
	}
	return NormalizeChannelPriceSyncConfig(decoded)
}

// ChannelPriceSyncConfigToMap 把配置编码为 jsonmap.JSON 持久化格式。
func ChannelPriceSyncConfigToMap(cfg ChannelPriceSyncConfig) jsonmap.JSON {
	normalized := NormalizeChannelPriceSyncConfig(cfg)
	data, err := json.Marshal(normalized)
	if err != nil {
		return jsonmap.JSON{}
	}
	var out jsonmap.JSON
	if err := json.Unmarshal(data, &out); err != nil {
		return jsonmap.JSON{}
	}
	return out
}

// NormalizeChannelPriceSyncConfigJSON 是 settings Registry 使用的归一化回调。
func NormalizeChannelPriceSyncConfigJSON(raw jsonmap.JSON) jsonmap.JSON {
	return ChannelPriceSyncConfigToMap(DecodeChannelPriceSyncConfig(raw, DefaultChannelPriceSyncConfig()))
}
