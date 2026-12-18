package contract

import (
	"context"

	"github.com/dujiao-next/internal/shared/jsonmap"
)

// SettingsStore 定义直冲调价配置读取与写入所需的最小存储接口。
type SettingsStore interface {
	GetByKey(key string) (value jsonmap.JSON, found bool, err error)
	Upsert(key string, value jsonmap.JSON) (jsonmap.JSON, error)
}

// PriceQuote 表示从价格表接口解析出的单条原始定价信息。
type PriceQuote struct {
	Provider        string
	Country         string
	PlanKey         string
	Currency        string
	Amount          float64
	TaxInclusive    bool
	UsedPSPOverride bool
}

// PriceFetcher 定义外部价格表与汇率拉取端口。
type PriceFetcher interface {
	FetchProviderPlanPrice(ctx context.Context, provider, country, planKey, taxMode string) (*PriceQuote, error)
	FetchCNYRates(ctx context.Context) (map[string]float64, error)
}
