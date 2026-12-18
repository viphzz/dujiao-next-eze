package httpfetcher

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	channelpricesynccontract "github.com/dujiao-next/internal/modules/channelpricesync/contract"
)

const (
	defaultPricesBaseURL = "https://prices.easysub.site"
	defaultFXPrimaryURL  = "https://api.fxratesapi.com/latest?base=CNY"
	defaultFXFallbackURL = "https://api.coinbase.com/v2/exchange-rates?currency=CNY"
	defaultHTTPUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	maxResponseBodyBytes = 2 << 20
	defaultCacheTTL      = 30 * time.Second
)

type cachedProviderPayload struct {
	body      []byte
	expiresAt time.Time
}

type cachedFXRates struct {
	rates     map[string]float64
	expiresAt time.Time
}

// Fetcher 通过标准库 HTTP 客户端从 prices.easysub.site 与公开汇率接口获取实时价格。
type Fetcher struct {
	client        *http.Client
	pricesBaseURL string
	fxPrimaryURL  string
	fxFallbackURL string
	cacheTTL      time.Duration
	mu            sync.RWMutex
	providerCache map[string]cachedProviderPayload
	fxCache       *cachedFXRates
}

var _ channelpricesynccontract.PriceFetcher = (*Fetcher)(nil)

// New 创建带默认超时、30秒短缓存与公开数据源地址的 HTTP 价格抓取器。
func New() *Fetcher {
	return &Fetcher{
		client:        &http.Client{Timeout: 15 * time.Second},
		pricesBaseURL: defaultPricesBaseURL,
		fxPrimaryURL:  defaultFXPrimaryURL,
		fxFallbackURL: defaultFXFallbackURL,
		cacheTTL:      defaultCacheTTL,
		providerCache: make(map[string]cachedProviderPayload),
	}
}

// NewWithEndpoints 创建可覆盖接口地址的抓取器，主要用于单元测试。
func NewWithEndpoints(client *http.Client, pricesBaseURL, fxPrimaryURL, fxFallbackURL string) *Fetcher {
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	return &Fetcher{
		client:        client,
		pricesBaseURL: strings.TrimRight(pricesBaseURL, "/"),
		fxPrimaryURL:  fxPrimaryURL,
		fxFallbackURL: fxFallbackURL,
		cacheTTL:      0,
		providerCache: make(map[string]cachedProviderPayload),
	}
}

// FetchProviderPlanPrice 请求并解析指定厂商与国家下的套餐报价。
func (f *Fetcher) FetchProviderPlanPrice(ctx context.Context, provider, country, planKey, taxMode string) (*channelpricesynccontract.PriceQuote, error) {
	p := strings.ToLower(strings.TrimSpace(provider))
	c := strings.ToUpper(strings.TrimSpace(country))
	k := strings.TrimSpace(planKey)
	if p == "" || c == "" || k == "" {
		return nil, fmt.Errorf("invalid provider/country/plan_key: %q/%q/%q", provider, country, planKey)
	}

	cacheKey := p + "|" + c
	if f.cacheTTL > 0 {
		f.mu.RLock()
		entry, ok := f.providerCache[cacheKey]
		f.mu.RUnlock()
		if ok && time.Now().Before(entry.expiresAt) {
			return ParseProviderConfigPrice(entry.body, p, c, k, taxMode)
		}
	}

	url := fmt.Sprintf("%s/api/providers/%s/configs/%s", f.pricesBaseURL, p, c)
	body, err := f.getJSON(ctx, url, true)
	if err != nil {
		return nil, err
	}

	quote, err := ParseProviderConfigPrice(body, p, c, k, taxMode)
	if err != nil {
		return nil, err
	}
	if f.cacheTTL > 0 {
		f.mu.Lock()
		f.providerCache[cacheKey] = cachedProviderPayload{
			body:      body,
			expiresAt: time.Now().Add(f.cacheTTL),
		}
		f.mu.Unlock()
	}
	return quote, nil
}

// FetchCNYRates 获取以 CNY 为基准的汇率表（1 CNY = rates[CUR] 外币）。
func (f *Fetcher) FetchCNYRates(ctx context.Context) (map[string]float64, error) {
	if f.cacheTTL > 0 {
		f.mu.RLock()
		cached := f.fxCache
		f.mu.RUnlock()
		if cached != nil && time.Now().Before(cached.expiresAt) && len(cached.rates) > 0 {
			cloned := make(map[string]float64, len(cached.rates))
			for k, v := range cached.rates {
				cloned[k] = v
			}
			return cloned, nil
		}
	}

	var rates map[string]float64
	if primaryRates, err := f.fetchFXRatesAPI(ctx, f.fxPrimaryURL); err == nil && len(primaryRates) > 0 {
		rates = primaryRates
	} else {
		fallbackRates, fbErr := f.fetchCoinbaseRates(ctx, f.fxFallbackURL)
		if fbErr != nil {
			return nil, fbErr
		}
		rates = fallbackRates
	}
	rates["CNY"] = 1

	if f.cacheTTL > 0 {
		cloned := make(map[string]float64, len(rates))
		for k, v := range rates {
			cloned[k] = v
		}
		f.mu.Lock()
		f.fxCache = &cachedFXRates{
			rates:     cloned,
			expiresAt: time.Now().Add(f.cacheTTL),
		}
		f.mu.Unlock()
	}
	return rates, nil
}

func (f *Fetcher) fetchFXRatesAPI(ctx context.Context, endpoint string) (map[string]float64, error) {
	body, err := f.getJSON(ctx, endpoint, false)
	if err != nil {
		return nil, err
	}
	var payload struct {
		Rates map[string]float64 `json:"rates"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, err
	}
	if len(payload.Rates) == 0 {
		return nil, fmt.Errorf("fxratesapi returned empty rates")
	}
	out := make(map[string]float64, len(payload.Rates)+1)
	for cur, rate := range payload.Rates {
		if rate > 0 {
			out[strings.ToUpper(strings.TrimSpace(cur))] = rate
		}
	}
	return out, nil
}

func (f *Fetcher) fetchCoinbaseRates(ctx context.Context, endpoint string) (map[string]float64, error) {
	body, err := f.getJSON(ctx, endpoint, false)
	if err != nil {
		return nil, err
	}
	var payload struct {
		Data struct {
			Rates map[string]string `json:"rates"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, err
	}
	if len(payload.Data.Rates) == 0 {
		return nil, fmt.Errorf("coinbase returned empty rates")
	}
	out := make(map[string]float64, len(payload.Data.Rates)+1)
	for cur, rawRate := range payload.Data.Rates {
		if rate, parseErr := strconv.ParseFloat(strings.TrimSpace(rawRate), 64); parseErr == nil && rate > 0 {
			out[strings.ToUpper(strings.TrimSpace(cur))] = rate
		}
	}
	return out, nil
}

func (f *Fetcher) getJSON(ctx context.Context, targetURL string, withPricesHeaders bool) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", defaultHTTPUserAgent)
	req.Header.Set("Accept", "application/json")
	if withPricesHeaders {
		req.Header.Set("Referer", f.pricesBaseURL+"/")
		req.Header.Set("Origin", f.pricesBaseURL)
	}

	resp, err := f.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBodyBytes))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("http %d from %s", resp.StatusCode, targetURL)
	}
	return body, nil
}

// ParseProviderConfigPrice 从 prices.easysub.site 的单国家配置 JSON 中抽取目标套餐价格。
func ParseProviderConfigPrice(body []byte, provider, country, planKey, taxMode string) (*channelpricesynccontract.PriceQuote, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("decode provider config: %w", err)
	}

	wantExclusive := strings.ToLower(strings.TrimSpace(taxMode)) != "inclusive"

	if ccRaw, ok := raw["currency_config"]; ok {
		return parseCurrencyConfigPrice(ccRaw, provider, country, planKey, wantExclusive)
	}
	if plansRaw, ok := raw["plans"]; ok {
		currency := "USD"
		if curRaw, hasCur := raw["currency"]; hasCur {
			var parsedCur string
			if err := json.Unmarshal(curRaw, &parsedCur); err == nil && strings.TrimSpace(parsedCur) != "" {
				currency = strings.ToUpper(strings.TrimSpace(parsedCur))
			}
		}
		return parsePlansMinorPrice(plansRaw, provider, country, planKey, currency, wantExclusive)
	}
	return nil, fmt.Errorf("unsupported provider payload for %s/%s", provider, country)
}

func parseCurrencyConfigPrice(ccRaw json.RawMessage, provider, country, planKey string, wantExclusive bool) (*channelpricesynccontract.PriceQuote, error) {
	var cc map[string]json.RawMessage
	if err := json.Unmarshal(ccRaw, &cc); err != nil {
		return nil, fmt.Errorf("decode currency_config: %w", err)
	}
	var currency string
	if symRaw, ok := cc["symbol_code"]; ok {
		_ = json.Unmarshal(symRaw, &currency)
	}
	currency = strings.ToUpper(strings.TrimSpace(currency))
	if currency == "" {
		return nil, fmt.Errorf("missing symbol_code for %s/%s", provider, country)
	}

	planRaw, ok := cc[planKey]
	if !ok {
		return nil, fmt.Errorf("plan %q not found in %s/%s", planKey, provider, country)
	}
	var plan struct {
		Month *struct {
			Amount      float64 `json:"amount"`
			Tax         string  `json:"tax"`
			PSPOverride *struct {
				Amount float64 `json:"amount"`
				Tax    string  `json:"tax"`
			} `json:"psp_override"`
		} `json:"month"`
	}
	if err := json.Unmarshal(planRaw, &plan); err != nil || plan.Month == nil {
		return nil, fmt.Errorf("invalid month plan %q in %s/%s", planKey, provider, country)
	}

	amount := plan.Month.Amount
	taxInclusive := strings.EqualFold(strings.TrimSpace(plan.Month.Tax), "inclusive")
	usedOverride := false
	if wantExclusive && plan.Month.PSPOverride != nil && plan.Month.PSPOverride.Amount > 0 {
		amount = plan.Month.PSPOverride.Amount
		taxInclusive = strings.EqualFold(strings.TrimSpace(plan.Month.PSPOverride.Tax), "inclusive")
		usedOverride = true
	}
	if amount <= 0 {
		return nil, fmt.Errorf("non-positive amount for %s/%s/%s", provider, country, planKey)
	}

	return &channelpricesynccontract.PriceQuote{
		Provider:        provider,
		Country:         country,
		PlanKey:         planKey,
		Currency:        currency,
		Amount:          amount,
		TaxInclusive:    taxInclusive,
		UsedPSPOverride: usedOverride,
	}, nil
}

func parsePlansMinorPrice(plansRaw json.RawMessage, provider, country, planKey, fallbackCurrency string, wantExclusive bool) (*channelpricesynccontract.PriceQuote, error) {
	var plans map[string]struct {
		AmountMinor        *float64 `json:"amount_minor"`
		AmountMinorInclTax *float64 `json:"amount_minor_incl_tax"`
		Currency           string   `json:"currency"`
	}
	if err := json.Unmarshal(plansRaw, &plans); err != nil {
		return nil, fmt.Errorf("decode plans: %w", err)
	}
	plan, ok := plans[planKey]
	if !ok {
		return nil, fmt.Errorf("plan %q not found in %s/%s", planKey, provider, country)
	}
	currency := strings.ToUpper(strings.TrimSpace(plan.Currency))
	if currency == "" {
		currency = fallbackCurrency
	}

	var minor float64
	taxInclusive := false
	if !wantExclusive && plan.AmountMinorInclTax != nil && *plan.AmountMinorInclTax > 0 {
		minor = *plan.AmountMinorInclTax
		taxInclusive = true
	} else if plan.AmountMinor != nil && *plan.AmountMinor > 0 {
		minor = *plan.AmountMinor
	}
	if minor <= 0 {
		return nil, fmt.Errorf("non-positive minor amount for %s/%s/%s", provider, country, planKey)
	}

	return &channelpricesynccontract.PriceQuote{
		Provider:     provider,
		Country:      country,
		PlanKey:      planKey,
		Currency:     currency,
		Amount:       minor / 100.0,
		TaxInclusive: taxInclusive,
	}, nil
}
