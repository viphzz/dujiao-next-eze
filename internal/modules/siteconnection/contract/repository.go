package contract

import siteconnectiondomain "github.com/dujiao-next/internal/modules/siteconnection/domain"

// ListFilter 是连接列表查询条件。
type ListFilter struct {
	Status   string
	Page     int
	PageSize int
}

// MarkupPreviewInput 是后台试算改价效果时传入的草稿定价配置。
type MarkupPreviewInput struct {
	ExchangeRate       *float64                                `json:"exchange_rate"`
	PriceMarkupPercent *float64                                `json:"price_markup_percent"`
	PriceRoundingMode  *string                                 `json:"price_rounding_mode"`
	CategoryMarkups    map[string]float64                      `json:"category_markups"`
	PriceMarkupTiers   *[]siteconnectiondomain.PriceMarkupTier `json:"price_markup_tiers"`
}

// MarkupPreviewItem 描述单个已映射 SKU 在试算配置下的新旧价格对比。
type MarkupPreviewItem struct {
	ProductID        uint    `json:"product_id"`
	ProductTitle     string  `json:"product_title"`
	SKUID            uint    `json:"sku_id"`
	SKUCode          string  `json:"sku_code"`
	IsActive         bool    `json:"is_active"`
	UpstreamPrice    float64 `json:"upstream_price"`
	CostPrice        float64 `json:"cost_price"`
	CurrentPrice     float64 `json:"current_price"`
	NewPrice         float64 `json:"new_price"`
	PriceDiff        float64 `json:"price_diff"`
	NewMarginPercent float64 `json:"new_margin_percent"`
	MarkupPercent    float64 `json:"markup_percent"`
	RoundingMode     string  `json:"rounding_mode"`
	RuleSource       string  `json:"rule_source"`
}

// MarkupPreviewResult 是后台改价试算接口的汇总返回。
type MarkupPreviewResult struct {
	TotalSKUs      int                 `json:"total_skus"`
	IncreasedCount int                 `json:"increased_count"`
	DecreasedCount int                 `json:"decreased_count"`
	UnchangedCount int                 `json:"unchanged_count"`
	Items          []MarkupPreviewItem `json:"items"`
}

// Repository 是连接持久化端口。
type Repository interface {
	GetByID(id uint) (*siteconnectiondomain.Connection, error)
	GetByApiKey(apiKey string) (*siteconnectiondomain.Connection, error)
	Create(conn *siteconnectiondomain.Connection) error
	Update(conn *siteconnectiondomain.Connection) error
	Delete(id uint) error
	List(filter ListFilter) ([]siteconnectiondomain.Connection, int64, error)
	ListActive() ([]siteconnectiondomain.Connection, error)
}
