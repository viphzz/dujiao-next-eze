package domain

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/jsonslice"

	"github.com/shopspring/decimal"
)

// PriceMarkupTier 描述按折算后本地成本价区间分档加价的单个档位。
// 匹配规则：min_price <= cost_price < max_price（max_price 为 nil 表示无上限）。
type PriceMarkupTier struct {
	MinPrice      float64  `json:"min_price"`
	MaxPrice      *float64 `json:"max_price,omitempty"`
	MarkupPercent float64  `json:"markup_percent"`
	RoundingMode  string   `json:"rounding_mode,omitempty"`
}

// PriceMarkupTiers 是连接的价格加价档位列表。
type PriceMarkupTiers []PriceMarkupTier

// Value 实现 driver.Valuer 接口。
func (t PriceMarkupTiers) Value() (driver.Value, error) {
	if t == nil {
		return nil, nil
	}
	return json.Marshal(t)
}

// Scan 实现 sql.Scanner 接口，同时兼容 SQLite/Postgres 的 []byte 与 string 表现形式。
func (t *PriceMarkupTiers) Scan(value interface{}) error {
	if value == nil {
		*t = PriceMarkupTiers{}
		return nil
	}
	var data []byte
	switch v := value.(type) {
	case []byte:
		data = v
	case string:
		data = []byte(v)
	default:
		*t = PriceMarkupTiers{}
		return nil
	}
	if len(data) == 0 {
		*t = PriceMarkupTiers{}
		return nil
	}
	return json.Unmarshal(data, t)
}

// ErrInvalidPriceMarkupTiers 表示价格档位配置无效或存在重叠。
var ErrInvalidPriceMarkupTiers = errors.New("invalid price markup tiers")

// IsValidPriceRoundingMode 判断取整模式是否受支持。
func IsValidPriceRoundingMode(mode string, allowEmpty bool) bool {
	trimmed := strings.TrimSpace(mode)
	if trimmed == "" {
		return allowEmpty
	}
	switch trimmed {
	case "none", "ceil_int", "ceil_tenth", "ceil_5":
		return true
	default:
		return false
	}
}

// ValidateAndNormalizePriceMarkupTiers 校验并按 min_price 升序归一化价格档位。
func ValidateAndNormalizePriceMarkupTiers(input []PriceMarkupTier) (PriceMarkupTiers, error) {
	if len(input) == 0 {
		return PriceMarkupTiers{}, nil
	}
	out := make(PriceMarkupTiers, 0, len(input))
	for _, tier := range input {
		if math.IsNaN(tier.MinPrice) || math.IsInf(tier.MinPrice, 0) || tier.MinPrice < 0 {
			return nil, ErrInvalidPriceMarkupTiers
		}
		if math.IsNaN(tier.MarkupPercent) || math.IsInf(tier.MarkupPercent, 0) || tier.MarkupPercent < 0 {
			return nil, ErrInvalidPriceMarkupTiers
		}
		var maxPtr *float64
		if tier.MaxPrice != nil {
			maxVal := *tier.MaxPrice
			if math.IsNaN(maxVal) || math.IsInf(maxVal, 0) || maxVal <= tier.MinPrice {
				return nil, ErrInvalidPriceMarkupTiers
			}
			v := maxVal
			maxPtr = &v
		}
		rounding := strings.TrimSpace(tier.RoundingMode)
		if !IsValidPriceRoundingMode(rounding, true) {
			return nil, ErrInvalidPriceMarkupTiers
		}
		out = append(out, PriceMarkupTier{
			MinPrice:      tier.MinPrice,
			MaxPrice:      maxPtr,
			MarkupPercent: tier.MarkupPercent,
			RoundingMode:  rounding,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].MinPrice != out[j].MinPrice {
			return out[i].MinPrice < out[j].MinPrice
		}
		if out[i].MaxPrice == nil {
			return false
		}
		if out[j].MaxPrice == nil {
			return true
		}
		return *out[i].MaxPrice < *out[j].MaxPrice
	})
	for i := 1; i < len(out); i++ {
		prev := out[i-1]
		curr := out[i]
		if prev.MaxPrice == nil || *prev.MaxPrice > curr.MinPrice {
			return nil, ErrInvalidPriceMarkupTiers
		}
	}
	return out, nil
}

// Connection 表示一个上游站点连接。
type Connection struct {
	ID                 uint             `gorm:"primarykey" json:"id"`
	Name               string           `gorm:"type:varchar(100);not null" json:"name"`
	BaseURL            string           `gorm:"type:varchar(500);not null" json:"base_url"`
	ApiKey             string           `gorm:"type:varchar(64);not null" json:"api_key"`
	ApiSecret          string           `gorm:"type:varchar(512);not null" json:"-"` // AES-256 加密存储
	Protocol           string           `gorm:"type:varchar(20);not null;default:'dujiao-next'" json:"protocol"`
	CallbackURL        string           `gorm:"type:varchar(500)" json:"callback_url"`
	Status             string           `gorm:"type:varchar(20);not null;default:'pending'" json:"status"`
	LastPingAt         *time.Time       `json:"last_ping_at,omitempty"`
	LastPingOK         bool             `gorm:"not null;default:false" json:"last_ping_ok"`
	RetryMax           int              `gorm:"not null;default:5" json:"retry_max"`
	RetryIntervals     string           `gorm:"type:varchar(200);not null;default:'[30,60,300]'" json:"retry_intervals"`
	ExchangeRate       decimal.Decimal  `gorm:"type:decimal(16,6);not null;default:1" json:"exchange_rate"`          // 汇率，上游价格 × 汇率 = 本地价格，默认 1
	PriceMarkupPercent decimal.Decimal  `gorm:"type:decimal(10,4);not null;default:0" json:"price_markup_percent"`   // 加价百分比，如 100 = +100%（翻倍）
	PriceRoundingMode  string           `gorm:"type:varchar(20);not null;default:'none'" json:"price_rounding_mode"` // none / ceil_int / ceil_tenth / ceil_5
	CategoryMarkups    jsonmap.JSON     `gorm:"type:json" json:"category_markups"`                                   // 按上游分类设置的加价百分比 {上游分类ID: 百分比}，未配置的分类回落到 PriceMarkupPercent；子分类继承父分类
	PriceMarkupTiers   PriceMarkupTiers `gorm:"type:json" json:"price_markup_tiers"`                                 // 按本地成本价区间分档加价列表，未命中分类加价时生效
	AutoSyncPrice      bool             `gorm:"not null;default:false" json:"auto_sync_price"`                       // 同步时自动更新本地价格
	MonitorReceiveMode string           `gorm:"type:varchar(24);not null;default:'all'" json:"monitor_receive_mode"` // 监控接收模式: all / selected_categories / none
	MonitorCategoryIDs jsonslice.Uints  `gorm:"type:json" json:"monitor_category_ids"`                               // 监控勾选的上游分类 ID 列表
	NotifyPushMode     string           `gorm:"type:varchar(24);not null;default:'all'" json:"notify_push_mode"`     // 通知推送模式: all / selected_categories / none
	NotifyCategoryIDs  jsonslice.Uints  `gorm:"type:json" json:"notify_category_ids"`                                // 通知勾选的上游分类 ID 列表
	CreatedAt          time.Time        `gorm:"index" json:"created_at"`
	UpdatedAt          time.Time        `gorm:"index" json:"updated_at"`
	DeletedAt          *time.Time       `gorm:"index" json:"-"`
}

// TableName 指定表名
func (Connection) TableName() string {
	return "site_connections"
}
