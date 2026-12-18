package format

import (
	"fmt"
	"strings"

	"github.com/dujiao-next/internal/constants"
)

func PickMessage(value interface{}, fallback string) string {
	normalized := strings.TrimSpace(fmt.Sprintf("%v", value))
	if normalized == "" || normalized == "<nil>" {
		return fallback
	}
	return normalized
}

func ApplyTestVariables(target map[string]interface{}, defaults map[string]interface{}) {
	if target == nil || len(defaults) == 0 {
		return
	}
	for key, value := range defaults {
		if _, exists := target[key]; exists {
			continue
		}
		target[key] = value
	}
}

func BuildTestVariables(scene, locale string) map[string]interface{} {
	locale = ResolveLocale(locale, constants.LocaleZhCN)
	switch strings.ToLower(strings.TrimSpace(scene)) {
	case constants.NotificationEventWalletRechargeSuccess:
		return map[string]interface{}{
			"customer_label":  localizedNotificationText(locale, "张三 <zhangsan@example.com>", "張三 <zhangsan@example.com>", "Alex Zhang <zhangsan@example.com>"),
			"customer_email":  "zhangsan@example.com",
			"recharge_no":     "RC202603230001",
			"amount":          "100.00",
			"currency":        "USD",
			"payment_channel": "epay/alipay",
		}
	case constants.NotificationEventOrderPaidSuccess:
		return map[string]interface{}{
			"customer_label":            localizedNotificationText(locale, "张三 <zhangsan@example.com>", "張三 <zhangsan@example.com>", "Alex Zhang <zhangsan@example.com>"),
			"customer_email":            "zhangsan@example.com",
			"order_no":                  "DJ202603230001",
			"amount":                    "299.00",
			"currency":                  "USD",
			"payment_channel":           "epay/alipay",
			"items_summary":             buildNotificationTestOrderItems(locale),
			"fulfillment_items_summary": buildNotificationTestFulfillmentItems(locale),
			"delivery_summary":          BuildDeliverySummary(locale, OrderItemCounts{Total: 2, Auto: 1, Manual: 1}),
		}
	case constants.NotificationEventManualFulfillmentPending:
		return map[string]interface{}{
			"customer_label":            localizedNotificationText(locale, "张三 <zhangsan@example.com>", "張三 <zhangsan@example.com>", "Alex Zhang <zhangsan@example.com>"),
			"customer_email":            "zhangsan@example.com",
			"order_no":                  "DJ202603230001",
			"order_status":              constants.OrderStatusPaid,
			"fulfillment_items_summary": buildNotificationTestFulfillmentItems(locale),
			"delivery_summary":          BuildDeliverySummary(locale, OrderItemCounts{Total: 2, Auto: 1, Manual: 1}),
		}
	case constants.NotificationEventUpstreamProductChange:
		return map[string]interface{}{
			"connection_name":     "Demo Upstream",
			"category_name":       localizedNotificationText(locale, "AI 会员", "AI 會員", "AI Membership"),
			"product_title":       localizedNotificationText(locale, "ChatGPT Plus 官方直充", "ChatGPT Plus 官方直充", "ChatGPT Plus Direct Top-up"),
			"local_product_id":    "1",
			"upstream_product_id": "101",
			"change_type":         "price_changed",
			"change_type_label":   localizedNotificationText(locale, "价格变更", "價格變更", "Price changed"),
			"changes_summary": localizedNotificationText(
				locale,
				"- SKU #1001 上游价格：10.00 -> 12.00（本地售价：12.00 -> 14.40）",
				"- SKU #1001 上游價格：10.00 -> 12.00（本地售價：12.00 -> 14.40）",
				"- SKU #1001 upstream price: 10.00 -> 12.00 (local price: 12.00 -> 14.40)",
			),
		}
	case constants.NotificationEventCustomerSupportMessage:
		return map[string]interface{}{
			"visitor_label": localizedNotificationText(locale, "访客 #A1B2", "訪客 #A1B2", "Visitor #A1B2"),
			"session_status": localizedNotificationText(
				locale,
				"咨询中",
				"諮詢中",
				"Active",
			),
			"message_preview": localizedNotificationText(
				locale,
				"你好，请问这个会员代充下单后多久发货？",
				"你好，請問這個會員代充下單後多久發貨？",
				"Hello, how fast is delivery after ordering this membership top-up?",
			),
		}
	default:
		return map[string]interface{}{
			"alert_type":             alertTypeLabelByType(locale, constants.NotificationAlertTypeLowStockProducts),
			"alert_type_label":       alertTypeLabelByType(locale, constants.NotificationAlertTypeLowStockProducts),
			"alert_level":            "warning",
			"alert_value":            "2",
			"alert_threshold":        "5",
			"affected_items_count":   "2",
			"affected_product_count": "2",
			"affected_items_summary": buildNotificationTestInventoryItems(locale),
			"message": localizedNotificationText(
				locale,
				"检测到 2 个低库存商品，涉及 2 个具体库存项；本类告警最短 30 分钟发送一次。",
				"偵測到 2 個低庫存商品，涉及 2 個具體庫存項；本類告警最短 30 分鐘發送一次。",
				"Detected 2 low-stock products across 2 inventory items; this alert is sent at most once every 30 minutes.",
			),
		}
	}
}

func buildNotificationTestOrderItems(locale string) string {
	return strings.Join([]string{
		localizedNotificationText(locale, "1. Netflix 年付 / 区域: HK x1 [自动交付]", "1. Netflix 年付 / 區域: HK x1 [自動交付]", "1. Netflix Annual / Region: HK x1 [Auto]"),
		localizedNotificationText(locale, "2. ChatGPT Plus 代充 / 周期: 1个月 x1 [人工交付]", "2. ChatGPT Plus 代充 / 週期: 1個月 x1 [人工交付]", "2. ChatGPT Plus Recharge / Cycle: 1 month x1 [Manual]"),
	}, "\n")
}

func buildNotificationTestFulfillmentItems(locale string) string {
	return localizedNotificationText(
		locale,
		"1. ChatGPT Plus 代充 / 周期: 1个月 x1 [人工交付]",
		"1. ChatGPT Plus 代充 / 週期: 1個月 x1 [人工交付]",
		"1. ChatGPT Plus Recharge / Cycle: 1 month x1 [Manual]",
	)
}

func buildNotificationTestInventoryItems(locale string) string {
	return strings.Join([]string{
		localizedNotificationText(locale, "1. Netflix 年付 / 区域: HK [自动交付] 剩余 1（低库存）", "1. Netflix 年付 / 區域: HK [自動交付] 剩餘 1（低庫存）", "1. Netflix Annual / Region: HK [Auto] | Remaining 1 (Low stock)"),
		localizedNotificationText(locale, "2. ChatGPT Plus 代充 / 周期: 1个月 [人工交付] 剩余 0（缺货）", "2. ChatGPT Plus 代充 / 週期: 1個月 [人工交付] 剩餘 0（缺貨）", "2. ChatGPT Plus Recharge / Cycle: 1 month [Manual] | Remaining 0 (Out of stock)"),
	}, "\n")
}
