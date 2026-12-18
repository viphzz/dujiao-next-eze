package application

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/dujiao-next/internal/constants"
	productcontract "github.com/dujiao-next/internal/modules/catalog/product/contract"
	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"
	channelpricesynccontract "github.com/dujiao-next/internal/modules/channelpricesync/contract"
	notificationcontract "github.com/dujiao-next/internal/modules/notification/contract"
	settingsintegration "github.com/dujiao-next/internal/modules/settings/schema/integration"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/shopspring/decimal"
)

type stubSettingsStore struct {
	data map[string]jsonmap.JSON
}

func (s *stubSettingsStore) GetByKey(key string) (jsonmap.JSON, bool, error) {
	v, ok := s.data[key]
	return v, ok, nil
}

func (s *stubSettingsStore) Upsert(key string, value jsonmap.JSON) (jsonmap.JSON, error) {
	if s.data == nil {
		s.data = map[string]jsonmap.JSON{}
	}
	s.data[key] = value
	return value, nil
}

type stubProductRepo struct {
	products map[uint]productdomain.Product
	quick    map[string]map[string]interface{}
}

func (r *stubProductRepo) List(filter productcontract.ListFilter) ([]productdomain.Product, int64, error) {
	var out []productdomain.Product
	for _, p := range r.products {
		out = append(out, p)
	}
	return out, int64(len(out)), nil
}
func (r *stubProductRepo) GetBySlug(string, bool) (*productdomain.Product, error) { return nil, nil }
func (r *stubProductRepo) GetByID(string) (*productdomain.Product, error)         { return nil, nil }
func (r *stubProductRepo) GetAdminByID(string) (*productdomain.Product, error)    { return nil, nil }
func (r *stubProductRepo) ListByIDs(ids []uint) ([]productdomain.Product, error) {
	var out []productdomain.Product
	for _, id := range ids {
		if p, ok := r.products[id]; ok {
			out = append(out, p)
		}
	}
	return out, nil
}
func (r *stubProductRepo) Create(*productdomain.Product) error         { return nil }
func (r *stubProductRepo) Update(*productdomain.Product) error         { return nil }
func (r *stubProductRepo) Delete(string) error                         { return nil }
func (r *stubProductRepo) CountBySlug(string, *string) (int64, error)  { return 0, nil }
func (r *stubProductRepo) ReserveManualStock(uint, int) (int64, error) { return 0, nil }
func (r *stubProductRepo) ReleaseManualStock(uint, int) (int64, error) { return 0, nil }
func (r *stubProductRepo) ConsumeManualStock(uint, int) (int64, error) { return 0, nil }
func (r *stubProductRepo) QuickUpdate(id string, fields map[string]interface{}) error {
	if r.quick == nil {
		r.quick = map[string]map[string]interface{}{}
	}
	r.quick[id] = fields
	return nil
}

type stubSKURepo struct {
	skus map[uint]productdomain.ProductSKU
}

func (r *stubSKURepo) ListByProduct(productID uint, onlyActive bool) ([]productdomain.ProductSKU, error) {
	var out []productdomain.ProductSKU
	for _, s := range r.skus {
		if s.ProductID == productID && (!onlyActive || s.IsActive) {
			out = append(out, s)
		}
	}
	return out, nil
}
func (r *stubSKURepo) GetByID(id uint) (*productdomain.ProductSKU, error) {
	if s, ok := r.skus[id]; ok {
		copySKU := s
		return &copySKU, nil
	}
	return nil, nil
}
func (r *stubSKURepo) GetByProductAndCode(uint, string) (*productdomain.ProductSKU, error) {
	return nil, nil
}
func (r *stubSKURepo) ListByIDs(ids []uint) ([]productdomain.ProductSKU, error) {
	var out []productdomain.ProductSKU
	for _, id := range ids {
		if s, ok := r.skus[id]; ok {
			out = append(out, s)
		}
	}
	return out, nil
}
func (r *stubSKURepo) Create(*productdomain.ProductSKU) error       { return nil }
func (r *stubSKURepo) CreateBatch([]productdomain.ProductSKU) error { return nil }
func (r *stubSKURepo) Update(item *productdomain.ProductSKU) error {
	r.skus[item.ID] = *item
	return nil
}
func (r *stubSKURepo) Delete(uint) error          { return nil }
func (r *stubSKURepo) DeleteByProduct(uint) error { return nil }
func (r *stubSKURepo) PurgeSoftDeletedByProductAndCode(uint, string) error {
	return nil
}
func (r *stubSKURepo) ReserveManualStock(uint, int) (int64, error) { return 0, nil }
func (r *stubSKURepo) ReleaseManualStock(uint, int) (int64, error) { return 0, nil }
func (r *stubSKURepo) ConsumeManualStock(uint, int) (int64, error) { return 0, nil }

type stubNotifier struct {
	inputs []notificationcontract.EnqueueInput
}

func (n *stubNotifier) Enqueue(input notificationcontract.EnqueueInput) error {
	n.inputs = append(n.inputs, input)
	return nil
}

type stubFetcher struct {
	quotes map[string]channelpricesynccontract.PriceQuote
	rates  map[string]float64
}

func (f *stubFetcher) FetchProviderPlanPrice(_ context.Context, provider, country, planKey, _ string) (*channelpricesynccontract.PriceQuote, error) {
	key := provider + "|" + country + "|" + planKey
	if q, ok := f.quotes[key]; ok {
		return &q, nil
	}
	return nil, fmt.Errorf("missing quote %s", key)
}
func (f *stubFetcher) FetchCNYRates(context.Context) (map[string]float64, error) {
	return f.rates, nil
}

func TestChannelPriceSync_FormulaDebounceCircuitBreakerAndRun(t *testing.T) {
	settings := &stubSettingsStore{data: map[string]jsonmap.JSON{}}
	products := &stubProductRepo{
		products: map[uint]productdomain.Product{
			2: {
				ID:        2,
				Slug:      "chatgpt-pro",
				TitleJSON: jsonmap.JSON{"zh-CN": "ChatGPT Pro"},
				IsActive:  true,
			},
		},
	}
	skus := &stubSKURepo{
		skus: map[uint]productdomain.ProductSKU{
			3: {
				ID:              3,
				ProductID:       2,
				SKUCode:         "chatgpt-pro100",
				SpecValuesJSON:  jsonmap.JSON{"zh-CN": "ChatGPT Pro100"},
				CostPriceAmount: money.FromDecimal(decimal.NewFromInt(560)),
				PriceAmount:     money.FromDecimal(decimal.NewFromInt(620)), // +16.73 cost (>= 2%) -> will_update (635)
				IsActive:        true,
			},
			4: {
				ID:              4,
				ProductID:       2,
				SKUCode:         "chatgpt-pro200",
				SpecValuesJSON:  jsonmap.JSON{"zh-CN": "ChatGPT Pro200"},
				CostPriceAmount: money.FromDecimal(decimal.NewFromInt(940)),
				PriceAmount:     money.FromDecimal(decimal.NewFromInt(1053)), // raw 937.72 -> 1055 (+2, < 5 & <1%) -> unchanged debounce
				IsActive:        true,
			},
			5: {
				ID:              5,
				ProductID:       2,
				SKUCode:         "chatgpt-pro500",
				SpecValuesJSON:  jsonmap.JSON{"zh-CN": "ChatGPT Pro500"},
				CostPriceAmount: money.FromDecimal(decimal.NewFromInt(2840)),
				PriceAmount:     money.FromDecimal(decimal.NewFromInt(3100)), // simulate 50% spike -> circuit breaker
				IsActive:        true,
			},
		},
	}
	notifier := &stubNotifier{}
	fetcher := &stubFetcher{
		rates: map[string]float64{
			"CLP": 1.0 / 0.006620,
			"PHP": 1.0 / 0.104569,
			"CNY": 1.0,
		},
		quotes: map[string]channelpricesynccontract.PriceQuote{
			"openai|CL|prolite": {Provider: "openai", Country: "CL", PlanKey: "prolite", Currency: "CLP", Amount: 86364.78, UsedPSPOverride: true},
			"openai|PH|pro":     {Provider: "openai", Country: "PH", PlanKey: "pro", Currency: "PHP", Amount: 8919.64, UsedPSPOverride: true},
			"openai|CL|promax":  {Provider: "openai", Country: "CL", PlanKey: "promax", Currency: "CLP", Amount: 700000.0, UsedPSPOverride: true},
		},
	}

	svc := NewService(settings, products, skus, notifier, fetcher)
	svc.nowFunc = func() time.Time { return time.Date(2026, 12, 18, 14, 20, 0, 0, time.FixedZone("CST", 8*3600)) }

	cfg, err := svc.GetConfigView()
	if err != nil {
		t.Fatalf("GetConfigView err: %v", err)
	}
	if len(cfg.Config.Rules) != 3 {
		t.Fatalf("expected 3 discovered preset rules, got %d", len(cfg.Config.Rules))
	}

	// Enable scheduled sync
	cfg.Config.Enabled = true
	if _, err := svc.UpdateConfig(cfg.Config); err != nil {
		t.Fatalf("UpdateConfig err: %v", err)
	}

	res, err := svc.RunSync(context.Background(), false)
	if err != nil {
		t.Fatalf("RunSync err: %v", err)
	}
	if res.Summary.Updated != 1 || res.Summary.Unchanged != 1 || res.Summary.CircuitBreaker != 1 {
		t.Fatalf("unexpected sync summary: %+v", res.Summary)
	}
	if got := skus.skus[3].PriceAmount.Decimal.StringFixed(2); got != "635.00" {
		t.Fatalf("expected pro100 updated to 635.00, got %s", got)
	}
	if got := skus.skus[4].PriceAmount.Decimal.StringFixed(2); got != "1053.00" {
		t.Fatalf("expected pro200 debounced at 1053.00, got %s", got)
	}
	if got := skus.skus[5].PriceAmount.Decimal.StringFixed(2); got != "3100.00" {
		t.Fatalf("expected pro500 circuit-broken at 3100.00, got %s", got)
	}
	if len(notifier.inputs) != 2 {
		t.Fatalf("expected 2 Feishu alert notifications (circuit breaker + summary), got %d", len(notifier.inputs))
	}
	if notifier.inputs[0].EventType != constants.NotificationEventExceptionAlert {
		t.Fatalf("unexpected notification event type: %s", notifier.inputs[0].EventType)
	}
	if products.quick["2"] == nil {
		t.Fatalf("expected product 2 min price quick update")
	}

	// Scheduled run immediately afterwards should skip due to interval_hours
	res2, err := svc.RunSync(context.Background(), true)
	if err != nil {
		t.Fatalf("scheduled RunSync err: %v", err)
	}
	if len(res2.Items) != 0 {
		t.Fatalf("expected scheduled run within interval to no-op, got %d items", len(res2.Items))
	}
	_ = settingsintegration.DefaultChannelPriceSyncConfig()
}

func TestChannelPriceSync_DynamicDebounceCostOnlyLossFloorAndForce(t *testing.T) {
	settings := &stubSettingsStore{data: map[string]jsonmap.JSON{}}
	products := &stubProductRepo{
		products: map[uint]productdomain.Product{
			1: {ID: 1, Slug: "gemini", TitleJSON: jsonmap.JSON{"zh-CN": "Gemini"}, IsActive: true},
			2: {ID: 2, Slug: "pro", TitleJSON: jsonmap.JSON{"zh-CN": "ChatGPT Pro"}, IsActive: true},
			3: {ID: 3, Slug: "claude", TitleJSON: jsonmap.JSON{"zh-CN": "Claude"}, IsActive: true},
		},
	}
	// 动态防抖阈值: max(2.0, currentCost * 2%)
	// 1) google-ai-plus: currentCost=31 -> 阈值=2.0; 新成本=32.0 (+1.0 < 2.0) 应防抖（即使零售从35->36达2.86%也不绕过）
	// 2) chatgpt-pro100: currentCost=575 -> 阈值=11.5; 新成本=576.39 (+1.39 < 11.5) 应防抖（售价不变且不跨步长跳价）
	// 3) claude-max-5x: currentCost=670 -> 阈值=13.4; 新成本=685.0 (+15.0 >= 13.4), 售价 685*1.18=808.3->810? wait: set markup so retail stays 800
	//    用 currentCost=665 -> 阈值=13.3; 新成本=679.0 (+14.0 >= 13.3), 679*1.18=801.22 -> ceil_5=805? 用 675*1.18=796.5 -> ceil_5=800!
	//    660 -> 阈值=13.2; 新成本=675.0 (+15.0 >= 13.2), 675*1.18=796.5 -> ceil_5=800 (与当前 800 相同 -> cost_only 静默改成本!)
	// 4) chatgpt-pro500: currentCost=2840 -> 阈值=56.8; 新成本=2860.0 (+20.0 < 56.8) 应防抖
	skus := &stubSKURepo{
		skus: map[uint]productdomain.ProductSKU{
			13: {
				ID: 13, ProductID: 1, SKUCode: "google-ai-plus",
				SpecValuesJSON:  jsonmap.JSON{"zh-CN": "Google AI Plus"},
				CostPriceAmount: money.FromDecimal(decimal.NewFromInt(31)),
				PriceAmount:     money.FromDecimal(decimal.NewFromInt(35)),
				IsActive:        true,
			},
			3: {
				ID: 3, ProductID: 2, SKUCode: "chatgpt-pro100",
				SpecValuesJSON:  jsonmap.JSON{"zh-CN": "ChatGPT Pro100"},
				CostPriceAmount: money.FromDecimal(decimal.NewFromInt(575)),
				PriceAmount:     money.FromDecimal(decimal.NewFromInt(620)),
				IsActive:        true,
			},
			7: {
				ID: 7, ProductID: 3, SKUCode: "claude-max-5x",
				SpecValuesJSON:  jsonmap.JSON{"zh-CN": "Claude Max 5x"},
				CostPriceAmount: money.FromDecimal(decimal.NewFromInt(660)),
				PriceAmount:     money.FromDecimal(decimal.NewFromInt(800)),
				IsActive:        true,
			},
			5: {
				ID: 5, ProductID: 2, SKUCode: "chatgpt-pro500",
				SpecValuesJSON:  jsonmap.JSON{"zh-CN": "ChatGPT Pro500"},
				CostPriceAmount: money.FromDecimal(decimal.NewFromInt(2840)),
				PriceAmount:     money.FromDecimal(decimal.NewFromInt(3100)),
				IsActive:        true,
			},
		},
	}
	notifier := &stubNotifier{}
	fetcher := &stubFetcher{
		rates: map[string]float64{"CNY": 1.0},
		quotes: map[string]channelpricesynccontract.PriceQuote{
			"gemini|TR|ai_plus":        {Provider: "gemini", Country: "TR", PlanKey: "ai_plus", Currency: "CNY", Amount: 27.0},         // newCost = 32.0 (+1.0 < 2.0)
			"openai|CL|prolite":        {Provider: "openai", Country: "CL", PlanKey: "prolite", Currency: "CNY", Amount: 571.39},       // newCost = 576.39 (+1.39 < 11.5)
			"claude|US|max_5x_monthly": {Provider: "claude", Country: "US", PlanKey: "max_5x_monthly", Currency: "CNY", Amount: 670.0}, // newCost = 675.0 (+15.0 >= 13.2), retail stays 800
			"openai|CL|promax":         {Provider: "openai", Country: "CL", PlanKey: "promax", Currency: "CNY", Amount: 2855.0},        // newCost = 2860.0 (+20 < 56.8)
		},
	}

	svc := NewService(settings, products, skus, notifier, fetcher)
	cfg, err := svc.GetConfigView()
	if err != nil {
		t.Fatalf("GetConfigView err: %v", err)
	}
	if _, err := svc.UpdateConfig(cfg.Config); err != nil {
		t.Fatalf("UpdateConfig err: %v", err)
	}

	res, err := svc.RunSync(context.Background(), false)
	if err != nil {
		t.Fatalf("RunSync err: %v", err)
	}
	// pro100/ai_plus/pro500 被防抖跳过 (3), max-5x 仅静默更新成本 (1), 无售价变化所以不推飞书
	if res.Summary.Unchanged != 3 || res.Summary.CostOnly != 1 || res.Summary.Updated != 0 {
		t.Fatalf("unexpected summary: %+v", res.Summary)
	}
	if got := skus.skus[13].PriceAmount.Decimal.StringFixed(2); got != "35.00" {
		t.Fatalf("expected google-ai-plus debounced at 35.00, got %s", got)
	}
	if got := skus.skus[7].CostPriceAmount.Decimal.StringFixed(2); got != "675.00" {
		t.Fatalf("expected claude-max-5x cost silently updated to 675.00, got %s", got)
	}
	if got := skus.skus[7].PriceAmount.Decimal.StringFixed(2); got != "800.00" {
		t.Fatalf("expected claude-max-5x retail kept at 800.00, got %s", got)
	}
	if len(notifier.inputs) != 0 {
		t.Fatalf("expected 0 Feishu alerts when only cost updated silently, got %d", len(notifier.inputs))
	}

	// 验证手动 ignoreDebounce=true 时，即使成本没变也按最新规则重算售价（pro100: 576.39*1.10 -> 635, ai_plus: 32*1.15 -> 37）
	forceRes, err := svc.RunSyncWithOptions(context.Background(), false, true)
	if err != nil {
		t.Fatalf("force RunSyncWithOptions err: %v", err)
	}
	if forceRes.Summary.Updated != 3 || forceRes.Summary.CostOnly != 0 {
		t.Fatalf("unexpected force sync summary: %+v", forceRes.Summary)
	}
	if got := skus.skus[3].PriceAmount.Decimal.StringFixed(2); got != "635.00" {
		t.Fatalf("expected forced pro100 at 635.00, got %s", got)
	}
	if got := skus.skus[5].PriceAmount.Decimal.StringFixed(2); got != "3120.00" {
		t.Fatalf("expected forced pro500 at 3120.00, got %s", got)
	}
	if len(notifier.inputs) != 1 {
		t.Fatalf("expected 1 Feishu alert after forced retail updates, got %d", len(notifier.inputs))
	}

	// 验证防亏本兜底：若新成本 >= 当前售价（如 pro100 仅略高于 635），即使在防抖阈值内也会强制放行
	pro100SKU := skus.skus[3]
	pro100SKU.CostPriceAmount = money.FromDecimal(decimal.NewFromInt(634)) // 阈值=12.68，让成本到 640 (+6 < 12.68) 但已 >= 售价 635！
	skus.skus[3] = pro100SKU
	fetcher.quotes["openai|CL|prolite"] = channelpricesynccontract.PriceQuote{
		Provider: "openai", Country: "CL", PlanKey: "prolite", Currency: "CNY", Amount: 635.0, // newCost = 640 >= 635
	}
	lossRes, err := svc.RunSync(context.Background(), false)
	if err != nil {
		t.Fatalf("loss-prevention RunSync err: %v", err)
	}
	if got := skus.skus[3].PriceAmount.Decimal.StringFixed(2); got != "705.00" {
		t.Fatalf("expected loss-prevention bypass to update pro100 to 705.00 (summary=%+v), got %s", lossRes.Summary, got)
	}
}
