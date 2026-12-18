package application

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/dujiao-next/internal/constants"
	productcontract "github.com/dujiao-next/internal/modules/catalog/product/contract"
	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"
	channelpricesynccontract "github.com/dujiao-next/internal/modules/channelpricesync/contract"
	notificationcontract "github.com/dujiao-next/internal/modules/notification/contract"
	settingsintegration "github.com/dujiao-next/internal/modules/settings/schema/integration"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/shopspring/decimal"
)

const (
	// SyncStatusWillUpdate 表示预览阶段检测出待更新价格。
	SyncStatusWillUpdate = "will_update"
	// SyncStatusUpdated 表示执行阶段已完成改价。
	SyncStatusUpdated = "updated"
	// SyncStatusCostOnly 表示成本达到阈值但取整后售价不变，仅静默刷新成本。
	SyncStatusCostOnly = "cost_only"
	// SyncStatusUnchanged 表示变动低于防抖阈值或无变化。
	SyncStatusUnchanged = "unchanged"
	// SyncStatusCircuitBreaker 表示触发安全防线熔断（超单次允许涨跌幅）。
	SyncStatusCircuitBreaker = "circuit_breaker"
	// SyncStatusDisabled 表示规则已关闭。
	SyncStatusDisabled = "disabled"
	// SyncStatusError 表示价格源/汇率缺失或 SKU 不存在。
	SyncStatusError = "error"
)

type presetRuleDef struct {
	skuCode       string
	provider      string
	country       string
	planKey       string
	taxMode       string
	markupPercent float64
	roundStep     int
}

var builtinDirectTopupPresets = []presetRuleDef{
	{skuCode: "chatgpt-go", provider: "openai", country: "EG", planKey: "go", taxMode: "exclusive", markupPercent: 30, roundStep: 1},
	{skuCode: "chatgpt-plus", provider: "openai", country: "PH", planKey: "plus", taxMode: "exclusive", markupPercent: 20, roundStep: 5},
	{skuCode: "chatgpt-pro100", provider: "openai", country: "CL", planKey: "prolite", taxMode: "exclusive", markupPercent: 10, roundStep: 5},
	{skuCode: "chatgpt-pro200", provider: "openai", country: "PH", planKey: "pro", taxMode: "exclusive", markupPercent: 12, roundStep: 5},
	{skuCode: "chatgpt-pro500", provider: "openai", country: "CL", planKey: "promax", taxMode: "exclusive", markupPercent: 9, roundStep: 5},
	{skuCode: "claude-pro", provider: "claude", country: "US", planKey: "pro_monthly", taxMode: "exclusive", markupPercent: 15, roundStep: 5},
	{skuCode: "claude-max-5x", provider: "claude", country: "US", planKey: "max_5x_monthly", taxMode: "exclusive", markupPercent: 18, roundStep: 5},
	{skuCode: "claude-max-20x", provider: "claude", country: "US", planKey: "max_20x_monthly", taxMode: "exclusive", markupPercent: 17, roundStep: 5},
	{skuCode: "grok-plus", provider: "grok", country: "BR", planKey: "plus", taxMode: "exclusive", markupPercent: 15, roundStep: 1},
	{skuCode: "grok-premium", provider: "grok", country: "BR", planKey: "premium", taxMode: "exclusive", markupPercent: 20, roundStep: 5},
	{skuCode: "grok-super", provider: "grok", country: "BR", planKey: "super", taxMode: "exclusive", markupPercent: 10, roundStep: 5},
	{skuCode: "grok-ultra", provider: "grok", country: "BR", planKey: "ultra", taxMode: "exclusive", markupPercent: 10, roundStep: 5},
	{skuCode: "google-ai-plus", provider: "gemini", country: "TR", planKey: "ai_plus", taxMode: "exclusive", markupPercent: 15, roundStep: 1},
	{skuCode: "google-ai-pro", provider: "gemini", country: "TR", planKey: "ai_pro", taxMode: "exclusive", markupPercent: 18, roundStep: 5},
	{skuCode: "google-ai-ultra-5x", provider: "gemini", country: "JP", planKey: "ai_ultra_100", taxMode: "exclusive", markupPercent: 10, roundStep: 5},
	{skuCode: "google-ai-ultra-20x", provider: "gemini", country: "TR", planKey: "ai_ultra_200", taxMode: "exclusive", markupPercent: 18, roundStep: 5},
}

// CountryOption 描述后台界面可选区服标签。
type CountryOption struct {
	Code  string `json:"code"`
	Label string `json:"label"`
}

// RuleView 描述单条 SKU 在后台展示与预览的结果明细。
type RuleView struct {
	ProductID         uint    `json:"product_id"`
	ProductTitle      string  `json:"product_title"`
	SKUID             uint    `json:"sku_id"`
	SKUCode           string  `json:"sku_code"`
	SKUName           string  `json:"sku_name"`
	Enabled           bool    `json:"enabled"`
	Provider          string  `json:"provider"`
	Country           string  `json:"country"`
	PlanKey           string  `json:"plan_key"`
	TaxMode           string  `json:"tax_mode"`
	MarkupPercent     float64 `json:"markup_percent"`
	RoundStep         int     `json:"round_step"`
	CurrentCost       float64 `json:"current_cost"`
	CurrentRetail     float64 `json:"current_retail"`
	SourceCurrency    string  `json:"source_currency,omitempty"`
	SourceAmount      float64 `json:"source_amount,omitempty"`
	SourceCNY         float64 `json:"source_cny,omitempty"`
	FXRate            float64 `json:"fx_rate,omitempty"`
	UsedPSPOverride   bool    `json:"used_psp_override,omitempty"`
	NewCost           float64 `json:"new_cost,omitempty"`
	NewRetail         float64 `json:"new_retail,omitempty"`
	RetailDiff        float64 `json:"retail_diff,omitempty"`
	RetailDiffPercent float64 `json:"retail_diff_percent,omitempty"`
	MarginPercent     float64 `json:"margin_percent,omitempty"`
	InternalRefPrice  float64 `json:"internal_ref_price,omitempty"`
	Status            string  `json:"status,omitempty"`
	Reason            string  `json:"reason,omitempty"`
}

// ConfigView 是 GET /channel-price-sync 的完整响应结构。
type ConfigView struct {
	Config         settingsintegration.ChannelPriceSyncConfig `json:"config"`
	Items          []RuleView                                 `json:"items"`
	CountryOptions []CountryOption                            `json:"country_options"`
}

// SyncSummary 汇总预览或同步执行统计。
type SyncSummary struct {
	Total          int `json:"total"`
	Updated        int `json:"updated"`
	WillUpdate     int `json:"will_update"`
	CostOnly       int `json:"cost_only"`
	Unchanged      int `json:"unchanged"`
	CircuitBreaker int `json:"circuit_breaker"`
	Disabled       int `json:"disabled"`
	Errors         int `json:"errors"`
}

// PreviewResult 表示价格预览或同步执行后的结果。
type PreviewResult struct {
	PreviewedAt string             `json:"previewed_at"`
	FXRates     map[string]float64 `json:"fx_rates,omitempty"`
	Items       []RuleView         `json:"items"`
	Summary     SyncSummary        `json:"summary"`
	LastSyncAt  string             `json:"last_sync_at,omitempty"`
}

// Service 负责直冲渠道价格表的获取、成本/毛利测算、风控熔断与定时写库同步。
type Service struct {
	settings channelpricesynccontract.SettingsStore
	products productcontract.Repository
	skus     productcontract.SKURepository
	notifier notificationcontract.NotificationEnqueuer
	fetcher  channelpricesynccontract.PriceFetcher
	nowFunc  func() time.Time
	runMu    sync.Mutex
}

// NewService 构造直冲渠道价格同步服务。
func NewService(
	settings channelpricesynccontract.SettingsStore,
	products productcontract.Repository,
	skus productcontract.SKURepository,
	notifier notificationcontract.NotificationEnqueuer,
	fetcher channelpricesynccontract.PriceFetcher,
) *Service {
	return &Service{
		settings: settings,
		products: products,
		skus:     skus,
		notifier: notifier,
		fetcher:  fetcher,
		nowFunc:  time.Now,
	}
}

// GetConfigView 获取配置并填充本地商品/SKU 名称与当前价格；若尚未配置规则则自动预填 16 个直冲 SKU。
func (s *Service) GetConfigView() (*ConfigView, error) {
	cfg, err := s.loadEffectiveConfig()
	if err != nil {
		return nil, err
	}
	items, _, _, err := s.hydrateRuleViews(cfg.Rules)
	if err != nil {
		return nil, err
	}
	return &ConfigView{
		Config:         cfg,
		Items:          items,
		CountryOptions: defaultCountryOptions(),
	}, nil
}

// UpdateConfig 校验、归一化并持久化直冲渠道调价配置。
func (s *Service) UpdateConfig(input settingsintegration.ChannelPriceSyncConfig) (*ConfigView, error) {
	if s == nil || s.settings == nil {
		return nil, fmt.Errorf("settings store is nil")
	}
	current, err := s.loadRawConfig()
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(input.LastSyncAt) == "" {
		input.LastSyncAt = current.LastSyncAt
	}
	normalized := settingsintegration.NormalizeChannelPriceSyncConfig(input)
	if _, err := s.settings.Upsert(
		constants.SettingKeyChannelPriceSyncConfig,
		settingsintegration.ChannelPriceSyncConfigToMap(normalized),
	); err != nil {
		return nil, err
	}
	items, _, _, err := s.hydrateRuleViews(normalized.Rules)
	if err != nil {
		return nil, err
	}
	return &ConfigView{
		Config:         normalized,
		Items:          items,
		CountryOptions: defaultCountryOptions(),
	}, nil
}

// Preview 拉取 prices.easysub.site 实时报价与汇率并测算每个 SKU 的新成本与建议售价（只读不改库）。
func (s *Service) Preview(ctx context.Context, override *settingsintegration.ChannelPriceSyncConfig) (*PreviewResult, error) {
	if s == nil || s.fetcher == nil {
		return nil, fmt.Errorf("channel price sync fetcher is nil")
	}
	var cfg settingsintegration.ChannelPriceSyncConfig
	var err error
	if override != nil {
		cfg = settingsintegration.NormalizeChannelPriceSyncConfig(*override)
	} else {
		cfg, err = s.loadEffectiveConfig()
		if err != nil {
			return nil, err
		}
	}
	return s.previewWithConfig(ctx, cfg, false)
}

func (s *Service) previewWithConfig(ctx context.Context, cfg settingsintegration.ChannelPriceSyncConfig, ignoreDebounce bool) (*PreviewResult, error) {
	if s == nil || s.fetcher == nil {
		return nil, fmt.Errorf("channel price sync fetcher is nil")
	}

	items, skuMap, _, err := s.hydrateRuleViews(cfg.Rules)
	if err != nil {
		return nil, err
	}

	fxRates, err := s.fetcher.FetchCNYRates(ctx)
	if err != nil {
		return nil, fmt.Errorf("fetch exchange rates: %w", err)
	}

	usedCurrencies := make(map[string]float64)
	quoteCache := make(map[string]*channelpricesynccontract.PriceQuote)
	quoteErrCache := make(map[string]error)
	summary := SyncSummary{Total: len(items)}

	for i := range items {
		item := &items[i]
		if !item.Enabled {
			item.Status = SyncStatusDisabled
			item.Reason = "已停用"
			summary.Disabled++
			continue
		}
		if skuMap[item.SKUID] == nil {
			item.Status = SyncStatusError
			item.Reason = "本地 SKU 不存在或已删除"
			summary.Errors++
			continue
		}

		cacheKey := strings.ToLower(item.Provider) + "|" + strings.ToUpper(item.Country) + "|" + item.PlanKey + "|" + strings.ToLower(item.TaxMode)
		quote, cached := quoteCache[cacheKey]
		qErr := quoteErrCache[cacheKey]
		if !cached && qErr == nil {
			quote, qErr = s.fetcher.FetchProviderPlanPrice(ctx, item.Provider, item.Country, item.PlanKey, item.TaxMode)
			if qErr == nil && quote != nil {
				quoteCache[cacheKey] = quote
			} else {
				quoteErrCache[cacheKey] = qErr
			}
		}
		if qErr != nil || quote == nil {
			item.Status = SyncStatusError
			if qErr != nil {
				item.Reason = qErr.Error()
			} else {
				item.Reason = "未获取到报价"
			}
			summary.Errors++
			continue
		}

		currency := strings.ToUpper(strings.TrimSpace(quote.Currency))
		rate := fxRates[currency]
		if rate <= 0 {
			item.Status = SyncStatusError
			item.Reason = fmt.Sprintf("缺少 %s 兑 CNY 汇率", currency)
			summary.Errors++
			continue
		}
		usedCurrencies[currency] = roundFloat(1.0/rate, 6)

		sourceCNY := roundMoney(quote.Amount / rate)
		newCost := roundMoney(sourceCNY + cfg.FixedCostAdd)
		rawRetail := newCost * (1.0 + item.MarkupPercent/100.0)
		newRetail := ceilToStep(rawRetail, item.RoundStep)
		internalRef := ceilToStep(newCost*1.05, item.RoundStep)

		item.SourceCurrency = currency
		item.SourceAmount = roundMoney(quote.Amount)
		item.SourceCNY = sourceCNY
		item.FXRate = roundFloat(1.0/rate, 6)
		item.UsedPSPOverride = quote.UsedPSPOverride
		item.NewCost = newCost
		item.NewRetail = newRetail
		item.InternalRefPrice = internalRef
		if newRetail > 0 {
			item.MarginPercent = roundFloat(((newRetail-newCost)/newRetail)*100.0, 1)
		}
		item.RetailDiff = roundMoney(newRetail - item.CurrentRetail)
		if item.CurrentRetail > 0 {
			item.RetailDiffPercent = roundFloat((item.RetailDiff/item.CurrentRetail)*100.0, 2)
		}

		costDiff := roundMoney(newCost - item.CurrentCost)
		retailChanged := math.Abs(item.RetailDiff) >= 0.01
		costChanged := math.Abs(costDiff) >= 0.01

		if newCost <= 0 || newRetail <= 0 {
			item.Status = SyncStatusError
			item.Reason = "计算出无效价格"
			summary.Errors++
			continue
		}
		if cfg.SafetyGuardEnabled && item.CurrentRetail > 0 && math.Abs(item.RetailDiffPercent) > cfg.MaxChangePercent {
			item.Status = SyncStatusCircuitBreaker
			item.Reason = fmt.Sprintf("单次变动 %.2f%% 超过安全阈值 %.0f%%", item.RetailDiffPercent, cfg.MaxChangePercent)
			summary.CircuitBreaker++
			continue
		}
		if !retailChanged && !costChanged {
			item.Status = SyncStatusUnchanged
			item.Reason = "无价格变化"
			summary.Unchanged++
			continue
		}

		// 防亏本兜底：当最新成本已经达到或高于当前售价时，跳过防抖直接更新售价。
		riskOfLoss := item.CurrentRetail > 0 && newCost >= item.CurrentRetail
		var debounceThreshold float64
		if item.CurrentCost > 0 {
			debounceThreshold = roundMoney(math.Max(cfg.MinDiffAmount, item.CurrentCost*cfg.MinDiffPercent/100.0))
		} else {
			debounceThreshold = roundMoney(cfg.MinDiffAmount)
		}

		if cfg.SafetyGuardEnabled && !ignoreDebounce && !riskOfLoss && debounceThreshold > 0 && math.Abs(costDiff) < debounceThreshold {
			item.Status = SyncStatusUnchanged
			item.Reason = fmt.Sprintf("成本变动 %.2f 元 < 动态防抖阈值 %.2f 元", math.Abs(costDiff), debounceThreshold)
			summary.Unchanged++
			continue
		}

		if !retailChanged {
			item.Status = SyncStatusCostOnly
			item.Reason = "仅刷新成本（售价不变）"
			summary.CostOnly++
			continue
		}

		item.Status = SyncStatusWillUpdate
		item.Reason = "待更新"
		summary.WillUpdate++
	}

	return &PreviewResult{
		PreviewedAt: s.nowFunc().Format(time.RFC3339),
		FXRates:     usedCurrencies,
		Items:       items,
		Summary:     summary,
		LastSyncAt:  cfg.LastSyncAt,
	}, nil
}

// RunSync 执行直冲价格同步。scheduled=true 时遵守开关与同步间隔限制；所有网络请求均在写库前完成。
func (s *Service) RunSync(ctx context.Context, scheduled bool) (*PreviewResult, error) {
	return s.RunSyncWithOptions(ctx, scheduled, false)
}

// RunSyncWithOptions 执行直冲价格同步；非定时手动触发时可通过 ignoreDebounce 强制按最新规则对齐售价。
func (s *Service) RunSyncWithOptions(ctx context.Context, scheduled bool, ignoreDebounce bool) (*PreviewResult, error) {
	if s == nil {
		return nil, fmt.Errorf("channel price sync service is nil")
	}
	if scheduled {
		ignoreDebounce = false
	}
	s.runMu.Lock()
	defer s.runMu.Unlock()

	cfg, err := s.loadEffectiveConfig()
	if err != nil {
		return nil, err
	}
	if scheduled {
		if !cfg.Enabled {
			return &PreviewResult{
				PreviewedAt: s.nowFunc().Format(time.RFC3339),
				Items:       []RuleView{},
				LastSyncAt:  cfg.LastSyncAt,
			}, nil
		}
		if strings.TrimSpace(cfg.LastSyncAt) != "" {
			if lastSync, parseErr := time.Parse(time.RFC3339, strings.TrimSpace(cfg.LastSyncAt)); parseErr == nil {
				if s.nowFunc().Sub(lastSync) < time.Duration(cfg.IntervalHours)*time.Hour {
					return &PreviewResult{
						PreviewedAt: s.nowFunc().Format(time.RFC3339),
						Items:       []RuleView{},
						LastSyncAt:  cfg.LastSyncAt,
					}, nil
				}
			}
		}
	}

	preview, err := s.previewWithConfig(ctx, cfg, ignoreDebounce)
	if err != nil {
		return nil, err
	}

	affectedProducts := make(map[uint]struct{})
	updatedLines := make([]string, 0)
	breakerLines := make([]string, 0)

	// 在完全脱离外部 HTTP 请求后，依次做短写库操作，兼容 SQLite 单写锁。
	for i := range preview.Items {
		item := &preview.Items[i]
		if item.Status == SyncStatusCircuitBreaker {
			breakerLines = append(breakerLines, fmt.Sprintf("- %s / %s: %.2f -> %.2f (%+.2f%%)",
				item.ProductTitle, item.SKUName, item.CurrentRetail, item.NewRetail, item.RetailDiffPercent))
			continue
		}
		if item.Status != SyncStatusWillUpdate && item.Status != SyncStatusCostOnly {
			continue
		}
		sku, getErr := s.skus.GetByID(item.SKUID)
		if getErr != nil || sku == nil {
			prevStatus := item.Status
			item.Status = SyncStatusError
			item.Reason = "读取 SKU 失败"
			if prevStatus == SyncStatusWillUpdate {
				preview.Summary.WillUpdate--
			} else {
				preview.Summary.CostOnly--
			}
			preview.Summary.Errors++
			continue
		}

		isCostOnly := item.Status == SyncStatusCostOnly
		sku.CostPriceAmount = money.FromDecimal(decimal.NewFromFloat(item.NewCost))
		if !isCostOnly {
			sku.PriceAmount = money.FromDecimal(decimal.NewFromFloat(item.NewRetail))
		}
		if updErr := s.skus.Update(sku); updErr != nil {
			item.Status = SyncStatusError
			item.Reason = updErr.Error()
			if isCostOnly {
				preview.Summary.CostOnly--
			} else {
				preview.Summary.WillUpdate--
			}
			preview.Summary.Errors++
			continue
		}

		affectedProducts[item.ProductID] = struct{}{}
		if isCostOnly {
			item.Reason = "已静默更新成本（售价不变）"
		} else {
			item.Status = SyncStatusUpdated
			item.Reason = "已更新"
			preview.Summary.WillUpdate--
			preview.Summary.Updated++
			updatedLines = append(updatedLines, fmt.Sprintf("- %s / %s: 成本 %.2f -> %.2f | 售价 %.2f -> %.2f",
				item.ProductTitle, item.SKUName, item.CurrentCost, item.NewCost, item.CurrentRetail, item.NewRetail))
		}
	}

	if err := s.syncAffectedProductsMinPrices(affectedProducts); err != nil {
		return nil, err
	}

	nowStr := s.nowFunc().Format(time.RFC3339)
	cfg.LastSyncAt = nowStr
	preview.LastSyncAt = nowStr
	if s.settings != nil {
		_, _ = s.settings.Upsert(
			constants.SettingKeyChannelPriceSyncConfig,
			settingsintegration.ChannelPriceSyncConfigToMap(cfg),
		)
	}

	if cfg.NotifyFeishu && s.notifier != nil {
		s.dispatchSyncNotifications(cfg, updatedLines, breakerLines)
	}

	return preview, nil
}

func (s *Service) syncAffectedProductsMinPrices(productIDs map[uint]struct{}) error {
	if len(productIDs) == 0 || s.products == nil || s.skus == nil {
		return nil
	}
	ids := make([]uint, 0, len(productIDs))
	for pid := range productIDs {
		ids = append(ids, pid)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })

	for _, pid := range ids {
		skus, err := s.skus.ListByProduct(pid, true)
		if err != nil || len(skus) == 0 {
			continue
		}
		minPrice := skus[0].PriceAmount.Decimal
		minCost := skus[0].CostPriceAmount.Decimal
		for _, sku := range skus[1:] {
			if sku.PriceAmount.Decimal.LessThan(minPrice) {
				minPrice = sku.PriceAmount.Decimal
			}
			if sku.CostPriceAmount.Decimal.GreaterThan(decimal.Zero) &&
				(minCost.LessThanOrEqual(decimal.Zero) || sku.CostPriceAmount.Decimal.LessThan(minCost)) {
				minCost = sku.CostPriceAmount.Decimal
			}
		}
		if err := s.products.QuickUpdate(strconv.FormatUint(uint64(pid), 10), map[string]interface{}{
			"price_amount":      money.FromDecimal(minPrice),
			"cost_price_amount": money.FromDecimal(minCost),
		}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) dispatchSyncNotifications(cfg settingsintegration.ChannelPriceSyncConfig, updatedLines, breakerLines []string) {
	if len(breakerLines) > 0 {
		_ = s.notifier.Enqueue(notificationcontract.EnqueueInput{
			EventType: constants.NotificationEventExceptionAlert,
			BizType:   constants.SettingKeyChannelPriceSyncConfig,
			BizID:     0,
			Data: map[string]interface{}{
				"alert_type":             "渠道自动调价熔断告警",
				"alert_level":            "warning",
				"alert_value":            fmt.Sprintf("%d", len(breakerLines)),
				"alert_threshold":        fmt.Sprintf("%.0f%%", cfg.MaxChangePercent),
				"message":                fmt.Sprintf("检测到 %d 个直冲 SKU 单次价格波动超过 %.0f%% 安全阈值，已自动跳过改价，请人工核查。", len(breakerLines), cfg.MaxChangePercent),
				"affected_items_summary": strings.Join(breakerLines, "\n"),
			},
		})
	}
	if len(updatedLines) > 0 {
		_ = s.notifier.Enqueue(notificationcontract.EnqueueInput{
			EventType: constants.NotificationEventExceptionAlert,
			BizType:   constants.SettingKeyChannelPriceSyncConfig,
			BizID:     1,
			Data: map[string]interface{}{
				"alert_type":             "直冲渠道自动调价汇总",
				"alert_level":            "info",
				"alert_value":            fmt.Sprintf("%d", len(updatedLines)),
				"alert_threshold":        fmt.Sprintf("动态防抖 >= max(%s元, %s%%)", strconv.FormatFloat(cfg.MinDiffAmount, 'f', -1, 64), strconv.FormatFloat(cfg.MinDiffPercent, 'f', -1, 64)),
				"message":                fmt.Sprintf("已根据 prices.easysub.site 实时报价同步更新 %d 个 SKU 成本与售价：", len(updatedLines)),
				"affected_items_summary": strings.Join(updatedLines, "\n"),
			},
		})
	}
}

func (s *Service) loadRawConfig() (settingsintegration.ChannelPriceSyncConfig, error) {
	fallback := settingsintegration.DefaultChannelPriceSyncConfig()
	if s.settings == nil {
		return fallback, nil
	}
	raw, found, err := s.settings.GetByKey(constants.SettingKeyChannelPriceSyncConfig)
	if err != nil {
		return fallback, err
	}
	if !found || len(raw) == 0 {
		return fallback, nil
	}
	return settingsintegration.DecodeChannelPriceSyncConfig(raw, fallback), nil
}

func (s *Service) loadEffectiveConfig() (settingsintegration.ChannelPriceSyncConfig, error) {
	cfg, err := s.loadRawConfig()
	if err != nil {
		return cfg, err
	}
	if len(cfg.Rules) == 0 {
		rules, discoverErr := s.discoverDefaultRules()
		if discoverErr != nil {
			return cfg, discoverErr
		}
		cfg.Rules = rules
	}
	return cfg, nil
}

func (s *Service) discoverDefaultRules() ([]settingsintegration.ChannelPriceSyncRule, error) {
	if s.products == nil || s.skus == nil {
		return []settingsintegration.ChannelPriceSyncRule{}, nil
	}
	products, err := s.listAllLocalProducts()
	if err != nil {
		return nil, err
	}
	skuByCode := make(map[string]productdomain.ProductSKU)
	for _, prod := range products {
		if prod.IsMapped {
			continue
		}
		skus, skuErr := s.skus.ListByProduct(prod.ID, false)
		if skuErr != nil {
			continue
		}
		for _, sku := range skus {
			code := strings.ToLower(strings.TrimSpace(sku.SKUCode))
			if code != "" {
				skuByCode[code] = sku
			}
		}
	}

	rules := make([]settingsintegration.ChannelPriceSyncRule, 0, len(builtinDirectTopupPresets))
	for _, preset := range builtinDirectTopupPresets {
		sku, ok := skuByCode[preset.skuCode]
		if !ok {
			continue
		}
		rules = append(rules, settingsintegration.NormalizeChannelPriceSyncRule(settingsintegration.ChannelPriceSyncRule{
			ProductID:     sku.ProductID,
			SKUID:         sku.ID,
			SKUCode:       sku.SKUCode,
			Enabled:       true,
			Provider:      preset.provider,
			Country:       preset.country,
			PlanKey:       preset.planKey,
			TaxMode:       preset.taxMode,
			MarkupPercent: preset.markupPercent,
			RoundStep:     preset.roundStep,
		}))
	}
	return rules, nil
}

func (s *Service) listAllLocalProducts() ([]productdomain.Product, error) {
	const pageSize = 200
	var all []productdomain.Product
	for page := 1; page <= 20; page++ {
		items, total, err := s.products.List(productcontract.ListFilter{
			Page:     page,
			PageSize: pageSize,
		})
		if err != nil {
			return nil, err
		}
		all = append(all, items...)
		if int64(len(all)) >= total || len(items) == 0 {
			break
		}
	}
	return all, nil
}

func (s *Service) hydrateRuleViews(rules []settingsintegration.ChannelPriceSyncRule) ([]RuleView, map[uint]*productdomain.ProductSKU, map[uint]*productdomain.Product, error) {
	skuIDs := make([]uint, 0, len(rules))
	productIDsMap := make(map[uint]struct{}, len(rules))
	for _, rule := range rules {
		if rule.SKUID > 0 {
			skuIDs = append(skuIDs, rule.SKUID)
		}
		if rule.ProductID > 0 {
			productIDsMap[rule.ProductID] = struct{}{}
		}
	}

	skuMap := make(map[uint]*productdomain.ProductSKU, len(skuIDs))
	if len(skuIDs) > 0 && s.skus != nil {
		skus, err := s.skus.ListByIDs(skuIDs)
		if err != nil {
			return nil, nil, nil, err
		}
		for i := range skus {
			sku := skus[i]
			skuMap[sku.ID] = &sku
			productIDsMap[sku.ProductID] = struct{}{}
		}
	}

	productIDs := make([]uint, 0, len(productIDsMap))
	for pid := range productIDsMap {
		productIDs = append(productIDs, pid)
	}
	productMap := make(map[uint]*productdomain.Product, len(productIDs))
	if len(productIDs) > 0 && s.products != nil {
		products, err := s.products.ListByIDs(productIDs)
		if err != nil {
			return nil, nil, nil, err
		}
		for i := range products {
			prod := products[i]
			productMap[prod.ID] = &prod
		}
	}

	views := make([]RuleView, 0, len(rules))
	for _, rule := range rules {
		view := RuleView{
			ProductID:     rule.ProductID,
			SKUID:         rule.SKUID,
			SKUCode:       rule.SKUCode,
			Enabled:       rule.Enabled,
			Provider:      rule.Provider,
			Country:       rule.Country,
			PlanKey:       rule.PlanKey,
			TaxMode:       rule.TaxMode,
			MarkupPercent: rule.MarkupPercent,
			RoundStep:     rule.RoundStep,
		}
		if prod := productMap[rule.ProductID]; prod != nil {
			view.ProductTitle = pickLocalized(prod.TitleJSON, prod.Slug)
		}
		if sku := skuMap[rule.SKUID]; sku != nil {
			view.SKUCode = sku.SKUCode
			view.SKUName = pickLocalized(sku.SpecValuesJSON, sku.SKUCode)
			view.CurrentCost, _ = sku.CostPriceAmount.Decimal.Float64()
			view.CurrentRetail, _ = sku.PriceAmount.Decimal.Float64()
			view.CurrentCost = roundMoney(view.CurrentCost)
			view.CurrentRetail = roundMoney(view.CurrentRetail)
		}
		views = append(views, view)
	}
	return views, skuMap, productMap, nil
}

func pickLocalized(m map[string]interface{}, fallback string) string {
	for _, key := range []string{"zh-CN", "zh-TW", "en-US"} {
		if raw, ok := m[key]; ok {
			if s, okStr := raw.(string); okStr && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
	}
	for _, raw := range m {
		if s, okStr := raw.(string); okStr && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return fallback
}

func ceilToStep(value float64, step int) float64 {
	if value <= 0 {
		return 0
	}
	if step != 1 && step != 5 && step != 10 {
		step = 5
	}
	s := float64(step)
	// 防止浮点表示误差导致刚好整倍数被进一位（例如 37.99999999999999 -> 38）
	rounded := math.Round(value*100.0) / 100.0
	return math.Ceil(rounded/s) * s
}

func roundMoney(v float64) float64 {
	return math.Round(v*100.0) / 100.0
}

func roundFloat(v float64, digits int) float64 {
	pow := math.Pow10(digits)
	return math.Round(v*pow) / pow
}

func defaultCountryOptions() []CountryOption {
	return []CountryOption{
		{Code: "US", Label: "US · 美国 (USD)"},
		{Code: "CL", Label: "CL · 智利 (CLP)"},
		{Code: "PH", Label: "PH · 菲律宾 (PHP)"},
		{Code: "EG", Label: "EG · 埃及 (EGP)"},
		{Code: "TR", Label: "TR · 土耳其 (TRY)"},
		{Code: "JP", Label: "JP · 日本 (JPY)"},
		{Code: "BR", Label: "BR · 巴西 (BRL)"},
		{Code: "IN", Label: "IN · 印度 (INR)"},
		{Code: "NG", Label: "NG · 尼日利亚 (NGN)"},
		{Code: "ID", Label: "ID · 印度尼西亚 (IDR)"},
		{Code: "PK", Label: "PK · 巴基斯坦 (PKR)"},
		{Code: "AR", Label: "AR · 阿根廷"},
		{Code: "CO", Label: "CO · 哥伦比亚 (COP)"},
		{Code: "VN", Label: "VN · 越南 (VND)"},
		{Code: "MY", Label: "MY · 马来西亚 (MYR)"},
		{Code: "GB", Label: "GB · 英国 (GBP)"},
	}
}
