package application

import (
	"fmt"
	"strconv"

	siteconnectiondomain "github.com/dujiao-next/internal/modules/siteconnection/domain"
	"github.com/dujiao-next/internal/shared/jsonmap"

	"github.com/shopspring/decimal"
)

// maxCategoryDepth 沿父分类向上查找加价时的最大层数，防止上游分类数据成环导致死循环。
const maxCategoryDepth = 16

// parseCategoryMarkup 把 category_markups 里的值转成百分比。
// 值只有两个来源：normalizeCategoryMarkups 写入前已转成 float64，从库里读回来
// （JSON 列）同样是 float64。无法解析或为负数时视为未配置。
func parseCategoryMarkup(raw interface{}) (decimal.Decimal, bool) {
	value, ok := raw.(float64)
	if !ok {
		return decimal.Zero, false
	}
	percent := decimal.NewFromFloat(value)
	if percent.IsNegative() {
		return decimal.Zero, false
	}
	return percent, true
}

// categoryMarkupsNeedParents 判断按分类算价是否真的需要父分类链。
// 该分类自己就配了加价时不必向上找，可以省掉一次 ListCategories。
// 上游分类 ID 为 0（未分类）时也无需继承——ResolveCategoryMarkup 直接返回默认值。
func categoryMarkupsNeedParents(markups jsonmap.JSON, upstreamCategoryID uint) bool {
	if len(markups) == 0 || upstreamCategoryID == 0 {
		return false
	}
	if _, ok := markups[strconv.FormatUint(uint64(upstreamCategoryID), 10)]; ok {
		return false
	}
	return true
}

// resolveCategoryMarkupWithHit 判断上游分类是否命中显式分类加价（包含显式配置的 0%）。
// 若命中（返回 (_, true)），调用方应直接使用该分类加价，不再继续匹配价格档位。
func resolveCategoryMarkupWithHit(markups jsonmap.JSON, upstreamCategoryID uint, parents map[uint]uint) (decimal.Decimal, bool) {
	if len(markups) == 0 || upstreamCategoryID == 0 {
		return decimal.Zero, false
	}
	current := upstreamCategoryID
	for depth := 0; depth < maxCategoryDepth && current != 0; depth++ {
		if raw, ok := markups[strconv.FormatUint(uint64(current), 10)]; ok {
			if percent, valid := parseCategoryMarkup(raw); valid {
				return percent, true
			}
		}
		current = parents[current]
	}
	return decimal.Zero, false
}

// ResolveCategoryMarkup 返回上游分类应使用的加价百分比。
// 先取该分类自己的配置；没有则沿父分类向上找（子分类继承父分类）；都没有则用连接默认加价。
// parents 为「上游分类 ID → 父分类 ID」，可为 nil（此时不继承，只看分类自身）。
func ResolveCategoryMarkup(defaultPercent decimal.Decimal, markups jsonmap.JSON, upstreamCategoryID uint, parents map[uint]uint) decimal.Decimal {
	if percent, hit := resolveCategoryMarkupWithHit(markups, upstreamCategoryID, parents); hit {
		return percent
	}
	return defaultPercent
}

// ResolvePriceTierMarkup 按折算后的本地成本价匹配价格加价档位（min_price <= costPrice < max_price）。
// tiers 会经过归一化校验再匹配，确保无序或未归一的输入（如试算草稿）也能正确按区间匹配。
func ResolvePriceTierMarkup(costPrice decimal.Decimal, tiers siteconnectiondomain.PriceMarkupTiers) (decimal.Decimal, string, string, bool) {
	if len(tiers) == 0 {
		return decimal.Zero, "", "", false
	}
	normalized, err := siteconnectiondomain.ValidateAndNormalizePriceMarkupTiers(tiers)
	if err != nil {
		normalized = tiers
	}
	for _, tier := range normalized {
		minDec := decimal.NewFromFloat(tier.MinPrice)
		if costPrice.LessThan(minDec) {
			continue
		}
		if tier.MaxPrice != nil {
			maxDec := decimal.NewFromFloat(*tier.MaxPrice)
			if !costPrice.LessThan(maxDec) {
				continue
			}
		}
		minStr := strconv.FormatFloat(tier.MinPrice, 'f', -1, 64)
		maxStr := "∞"
		if tier.MaxPrice != nil {
			maxStr = strconv.FormatFloat(*tier.MaxPrice, 'f', -1, 64)
		}
		label := fmt.Sprintf("[%s, %s)", minStr, maxStr)
		return decimal.NewFromFloat(tier.MarkupPercent), tier.RoundingMode, label, true
	}
	return decimal.Zero, "", "", false
}

// ResolveEffectivePricing 解析单条价格最终应采用的加价百分比、取整方式与规则来源。
// 优先级：显式分类加价 > 价格档位加价 > 连接默认加价。
func ResolveEffectivePricing(conn *siteconnectiondomain.Connection, upstreamPrice decimal.Decimal, upstreamCategoryID uint, categoryParents map[uint]uint) (decimal.Decimal, string, string) {
	if conn == nil {
		return decimal.Zero, "none", "default"
	}
	if catMarkup, hit := resolveCategoryMarkupWithHit(conn.CategoryMarkups, upstreamCategoryID, categoryParents); hit {
		return catMarkup, conn.PriceRoundingMode, "category"
	}
	costPrice := convertCurrency(upstreamPrice, conn.ExchangeRate)
	if tierMarkup, tierRounding, tierLabel, hit := ResolvePriceTierMarkup(costPrice, conn.PriceMarkupTiers); hit {
		rounding := tierRounding
		if rounding == "" {
			rounding = conn.PriceRoundingMode
		}
		return tierMarkup, rounding, tierLabel
	}
	return conn.PriceMarkupPercent, conn.PriceRoundingMode, "default"
}

// CalculateLocalPriceForConnection 按连接完整定价规则（分类加价 > 价格档位 > 连接默认）计算本地售价。
func CalculateLocalPriceForConnection(conn *siteconnectiondomain.Connection, upstreamPrice decimal.Decimal, upstreamCategoryID uint, categoryParents map[uint]uint) decimal.Decimal {
	if conn == nil {
		return upstreamPrice.Round(roundScale)
	}
	markupPercent, roundingMode, _ := ResolveEffectivePricing(conn, upstreamPrice, upstreamCategoryID, categoryParents)
	return CalculateLocalPrice(upstreamPrice, conn.ExchangeRate, markupPercent, roundingMode)
}

var (
	hundred    = decimal.NewFromInt(100)
	pointOne   = decimal.NewFromFloat(0.1)
	roundScale = int32(2)
)

// convertCurrency 仅按汇率转换，不应用加价。
// 用于计算成本价：上游价格 × 汇率 = 本地币种成本（不含加价利润）。
// exchangeRate 为 0 或负数时视为 1（同币种）。
func convertCurrency(upstreamPrice, exchangeRate decimal.Decimal) decimal.Decimal {
	if exchangeRate.LessThanOrEqual(decimal.Zero) {
		exchangeRate = decimal.NewFromInt(1)
	}
	return upstreamPrice.Mul(exchangeRate)
}

// CalculateLocalPrice 先按汇率转换，再应用加价和取整。
// 计算链路：上游价格 × 汇率 → 加价 → 取整 → 本地售价。
// exchangeRate 为 0 或负数时视为 1（同币种）。
func CalculateLocalPrice(upstreamPrice, exchangeRate, markupPercent decimal.Decimal, roundingMode string) decimal.Decimal {
	if exchangeRate.LessThanOrEqual(decimal.Zero) {
		exchangeRate = decimal.NewFromInt(1)
	}
	converted := upstreamPrice.Mul(exchangeRate)
	return CalculateMarkedUpPrice(converted, markupPercent, roundingMode)
}

// CalculateMarkedUpPrice 根据加价百分比计算本地售价。
// markupPercent=100 表示上浮 100%，即 upstream × 2。
// markupPercent=0 时直接返回原价（向后兼容）。
func CalculateMarkedUpPrice(upstreamPrice, markupPercent decimal.Decimal, roundingMode string) decimal.Decimal {
	if markupPercent.IsZero() {
		return upstreamPrice.Round(roundScale)
	}

	// result = upstreamPrice * (1 + markupPercent / 100)
	multiplier := decimal.NewFromInt(1).Add(markupPercent.Div(hundred))
	result := upstreamPrice.Mul(multiplier)

	if result.IsNegative() {
		return decimal.Zero
	}

	switch roundingMode {
	case "ceil_int":
		// 向上取整到整数：12.01 → 13
		if result.Equal(result.Floor()) {
			return result
		}
		return result.Ceil()
	case "ceil_tenth":
		// 向上取整到 0.1：12.34 → 12.40
		scaled := result.Div(pointOne)
		if scaled.Equal(scaled.Floor()) {
			return result.Round(1)
		}
		return scaled.Ceil().Mul(pointOne)
	case "ceil_5":
		// 向上取整到 5 元倍数：37 → 40
		five := decimal.NewFromInt(5)
		scaled := result.Div(five)
		if scaled.Equal(scaled.Floor()) {
			return result
		}
		return scaled.Ceil().Mul(five)
	default:
		return result.Round(roundScale)
	}
}
