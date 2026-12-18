package upstream

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/dujiao-next/internal/constants"
	"github.com/dujiao-next/internal/logger"
	siteconnectiondomain "github.com/dujiao-next/internal/modules/siteconnection/domain"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/google/uuid"
)

// DidipifaAdapter 对接「用户余额取货 API v1」（Bearer Token 协议）。
type DidipifaAdapter struct {
	baseURL string
	token   string
	client  *http.Client
}

var (
	_ Adapter          = (*DidipifaAdapter)(nil)
	_ OrderByNoAdapter = (*DidipifaAdapter)(nil)
)

// NewDidipifaAdapter 创建 didipifa 协议适配器，同时兼容仅填域名或带 /api/v1 后缀的 BaseURL。
func NewDidipifaAdapter(conn *siteconnectiondomain.Connection, _ string) *DidipifaAdapter {
	baseURL := strings.TrimRight(strings.TrimSpace(conn.BaseURL), "/")
	baseURL = strings.TrimSuffix(baseURL, "/api/v1")
	baseURL = strings.TrimRight(baseURL, "/")
	token := strings.TrimSpace(conn.ApiSecret)
	if token == "" {
		token = strings.TrimSpace(conn.ApiKey)
	}
	return &DidipifaAdapter{
		baseURL: baseURL,
		token:   token,
		client: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

type didipifaResponse struct {
	Code    json.RawMessage `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

func (r didipifaResponse) codeString() string {
	raw := strings.TrimSpace(string(r.Code))
	if raw == "" || raw == "null" {
		return ""
	}
	var s string
	if err := json.Unmarshal(r.Code, &s); err == nil {
		return strings.TrimSpace(s)
	}
	var n int64
	if err := json.Unmarshal(r.Code, &n); err == nil {
		return strconv.FormatInt(n, 10)
	}
	return strings.Trim(raw, `"`)
}

func (r didipifaResponse) isOK() bool {
	code := r.codeString()
	return code == "0" || code == ""
}

type didipifaAccount struct {
	Username string `json:"username"`
	Email    string `json:"email"`
	Balance  string `json:"balance"`
}

type didipifaGoods struct {
	ID              uint          `json:"id"`
	Name            string        `json:"name"`
	Price           string        `json:"price"`
	Stock           int           `json:"stock"`
	BuyLimit        int           `json:"buy_limit"`
	WholesalePrices []interface{} `json:"wholesale_prices"`
}

type didipifaOrder struct {
	OrderSN   string   `json:"order_sn"`
	RequestID string   `json:"request_id"`
	GoodsID   uint     `json:"goods_id"`
	Quantity  int      `json:"quantity"`
	Amount    string   `json:"amount"`
	Balance   string   `json:"balance"`
	Status    string   `json:"status"`
	Cards     []string `json:"cards"`
	Replayed  bool     `json:"replayed"`
	CreatedAt string   `json:"created_at"`
}

// Ping 测试连接并读取账户余额信息。
func (a *DidipifaAdapter) Ping(ctx context.Context) (*PingResult, error) {
	var account didipifaAccount
	if err := a.doRequest(ctx, http.MethodGet, "/api/v1/account", nil, &account); err != nil {
		return nil, err
	}
	siteName := strings.TrimSpace(account.Username)
	if siteName == "" {
		siteName = strings.TrimSpace(account.Email)
	}
	if siteName == "" {
		siteName = "didipifa"
	}
	return &PingResult{
		SiteName:        siteName,
		ProtocolVersion: "didipifa-v1",
		Balance:         strings.TrimSpace(account.Balance),
		Currency:        "CNY",
	}, nil
}

// ListCategories didipifa v1 接口无分类列表，返回不支持标记。
func (a *DidipifaAdapter) ListCategories(_ context.Context) (*CategoryListResult, error) {
	return &CategoryListResult{
		Supported:  false,
		Categories: []UpstreamCategory{},
	}, nil
}

// ListProducts 拉取在售商品列表并在内存中执行分页适配。
func (a *DidipifaAdapter) ListProducts(ctx context.Context, opts ListProductsOpts) (*ProductListResult, error) {
	var goodsList []didipifaGoods
	if err := a.doRequest(ctx, http.MethodGet, "/api/v1/goods", nil, &goodsList); err != nil {
		return nil, err
	}

	page := opts.Page
	if page < 1 {
		page = 1
	}
	pageSize := opts.PageSize
	if pageSize <= 0 {
		pageSize = 50
	}
	if pageSize > 200 {
		pageSize = 200
	}

	total := len(goodsList)
	start := (page - 1) * pageSize
	if start > total {
		start = total
	}
	end := start + pageSize
	if end > total {
		end = total
	}

	items := make([]UpstreamProduct, 0, end-start)
	for _, g := range goodsList[start:end] {
		items = append(items, toUpstreamProductFromDidipifa(g))
	}

	return &ProductListResult{
		Total:            total,
		Items:            items,
		Page:             page,
		PageSize:         pageSize,
		IncludesInactive: false,
	}, nil
}

// GetProduct 查询单个商品详情。
func (a *DidipifaAdapter) GetProduct(ctx context.Context, productID uint) (*UpstreamProduct, error) {
	var goods didipifaGoods
	path := fmt.Sprintf("/api/v1/goods/%d", productID)
	if err := a.doRequest(ctx, http.MethodGet, path, nil, &goods); err != nil {
		code := extractUpstreamErrorCode(err)
		if isDidipifaNotFoundError(err, code, "GOODS_NOT_FOUND") {
			return nil, ErrUpstreamProductUnavailable
		}
		return nil, err
	}
	product := toUpstreamProductFromDidipifa(goods)
	return &product, nil
}

// CreateOrder 调用余额购买并取卡接口，同步返回卡密交付信息。
func (a *DidipifaAdapter) CreateOrder(ctx context.Context, req CreateUpstreamOrderReq) (*CreateUpstreamOrderResp, error) {
	requestID := sanitizeDidipifaRequestID(req.TraceID, req.DownstreamOrderNo)
	qty := req.Quantity
	if qty < 1 {
		qty = 1
	}
	payload := map[string]interface{}{
		"goods_id":   req.SKUID,
		"quantity":   qty,
		"request_id": requestID,
	}

	var order didipifaOrder
	if err := a.doRequest(ctx, http.MethodPost, "/api/v1/orders", payload, &order); err != nil {
		code := extractUpstreamErrorCode(err)
		if code == "RATE_LIMITED" || extractUpstreamHTTPStatus(err) == http.StatusTooManyRequests {
			return &CreateUpstreamOrderResp{
				OK:           false,
				ErrorCode:    "upstream_rate_limited",
				ErrorMessage: err.Error(),
			}, nil
		}
		if code != "" {
			return &CreateUpstreamOrderResp{
				OK:           false,
				ErrorCode:    code,
				ErrorMessage: err.Error(),
			}, nil
		}
		return nil, err
	}

	now := time.Now()
	fulfillment := buildDidipifaFulfillment(order, now)
	return &CreateUpstreamOrderResp{
		OK:          true,
		OrderID:     0,
		OrderNo:     strings.TrimSpace(order.OrderSN),
		Status:      strings.TrimSpace(order.Status),
		Amount:      strings.TrimSpace(order.Amount),
		Currency:    "CNY",
		Fulfillment: fulfillment,
	}, nil
}

// GetOrder didipifa v1 仅支持字符串订单号查单，不支持数字 ID 查单。
func (a *DidipifaAdapter) GetOrder(_ context.Context, _ uint) (*UpstreamOrderDetail, error) {
	return nil, fmt.Errorf("didipifa protocol requires upstream order_sn rather than numeric order_id")
}

// GetOrderByNo 按字符串订单号查询 API 订单及卡密内容。
func (a *DidipifaAdapter) GetOrderByNo(ctx context.Context, orderNo string) (*UpstreamOrderDetail, error) {
	trimmedNo := strings.TrimSpace(orderNo)
	if trimmedNo == "" {
		return nil, fmt.Errorf("empty upstream order_sn")
	}
	var order didipifaOrder
	if err := a.doRequest(ctx, http.MethodGet, "/api/v1/orders/"+trimmedNo, nil, &order); err != nil {
		return nil, err
	}
	now := time.Now()
	return &UpstreamOrderDetail{
		OrderID:     0,
		OrderNo:     strings.TrimSpace(order.OrderSN),
		Status:      strings.TrimSpace(order.Status),
		Amount:      strings.TrimSpace(order.Amount),
		Currency:    "CNY",
		Fulfillment: buildDidipifaFulfillment(order, now),
	}, nil
}

// CancelOrder didipifa 余额下单后即时发货，不支持取消订单。
func (a *DidipifaAdapter) CancelOrder(_ context.Context, _ uint) error {
	return ErrUpstreamCancelNotAllowed
}

// DownloadImage didipifa 无商品图片字段，不下载图片。
func (a *DidipifaAdapter) DownloadImage(_ context.Context, _ string) (string, error) {
	return "", nil
}

func (a *DidipifaAdapter) doRequest(ctx context.Context, method, reqPath string, body interface{}, result interface{}) error {
	var bodyBytes []byte
	if body != nil {
		var err error
		bodyBytes, err = json.Marshal(body)
		if err != nil {
			return fmt.Errorf("marshal request body: %w", err)
		}
	}

	pacer := pacerFor("didipifa|" + a.baseURL)
	for attempt := 1; ; attempt++ {
		if err := pacer.wait(ctx); err != nil {
			return err
		}

		var bodyReader io.Reader
		if bodyBytes != nil {
			bodyReader = bytes.NewReader(bodyBytes)
		}

		req, err := http.NewRequestWithContext(ctx, method, a.baseURL+reqPath, bodyReader)
		if err != nil {
			return fmt.Errorf("create request: %w", err)
		}
		req.Header.Set("Authorization", "Bearer "+a.token)
		req.Header.Set("Accept", "application/json")
		if bodyBytes != nil {
			req.Header.Set("Content-Type", "application/json")
		}

		resp, err := a.client.Do(req)
		if err != nil {
			return fmt.Errorf("send request: %w", err)
		}
		respBody, readErr := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if readErr != nil {
			return fmt.Errorf("read response: %w", readErr)
		}

		if resp.StatusCode == http.StatusOK {
			var envelope didipifaResponse
			if err := json.Unmarshal(respBody, &envelope); err != nil {
				return fmt.Errorf("unmarshal didipifa envelope: %w", err)
			}
			if !envelope.isOK() {
				return &upstreamHTTPError{
					Status:  resp.StatusCode,
					Code:    envelope.codeString(),
					Message: strings.TrimSpace(envelope.Message),
					Body:    string(respBody),
				}
			}
			if result != nil && len(envelope.Data) > 0 && string(envelope.Data) != "null" {
				if err := json.Unmarshal(envelope.Data, result); err != nil {
					return fmt.Errorf("unmarshal didipifa data: %w", err)
				}
			}
			return nil
		}

		var errEnvelope didipifaResponse
		_ = json.Unmarshal(respBody, &errEnvelope)
		errCode := errEnvelope.codeString()
		errMsg := strings.TrimSpace(errEnvelope.Message)

		logger.Warnw("didipifa_request_error",
			"method", method, "path", reqPath,
			"status", resp.StatusCode, "code", errCode, "attempt", attempt, "body", string(respBody))

		if attempt < maxRequestAttempts && shouldRetryUpstream(resp.StatusCode, method) {
			wait := upstreamRetryWait(resp, attempt)
			if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) <= wait {
				return &upstreamHTTPError{Status: resp.StatusCode, Code: errCode, Message: errMsg, Body: string(respBody)}
			}
			if waitErr := sleepCtx(ctx, wait); waitErr != nil {
				return &upstreamHTTPError{Status: resp.StatusCode, Code: errCode, Message: errMsg, Body: string(respBody)}
			}
			continue
		}

		return &upstreamHTTPError{
			Status:  resp.StatusCode,
			Code:    errCode,
			Message: errMsg,
			Body:    string(respBody),
		}
	}
}

func toUpstreamProductFromDidipifa(g didipifaGoods) UpstreamProduct {
	stockStatus := constants.ProductStockStatusInStock
	stockQty := g.Stock
	if stockQty < 0 {
		stockStatus = constants.ProductStockStatusUnlimited
		stockQty = -1
	} else if stockQty == 0 {
		stockStatus = constants.ProductStockStatusOutOfStock
	}

	title := strings.TrimSpace(g.Name)
	if title == "" {
		title = fmt.Sprintf("Goods #%d", g.ID)
	}
	price := strings.TrimSpace(g.Price)
	if price == "" {
		price = "0.00"
	}

	return UpstreamProduct{
		ID:   g.ID,
		Slug: fmt.Sprintf("didipifa-%d", g.ID),
		Title: jsonmap.JSON{
			"zh-CN": title,
			"zh-TW": title,
			"en-US": title,
		},
		PriceAmount:     price,
		Currency:        "CNY",
		FulfillmentType: constants.FulfillmentTypeAuto,
		IsActive:        true,
		CategoryID:      0,
		SKUs: []UpstreamSKU{
			{
				ID:            g.ID,
				SKUCode:       "DEFAULT",
				SpecValues:    jsonmap.JSON{},
				PriceAmount:   price,
				StockStatus:   stockStatus,
				StockQuantity: stockQty,
				IsActive:      true,
			},
		},
		UpdatedAt: time.Now(),
	}
}

func buildDidipifaFulfillment(order didipifaOrder, now time.Time) *UpstreamFulfillment {
	if len(order.Cards) == 0 && strings.ToLower(strings.TrimSpace(order.Status)) != "completed" {
		return nil
	}
	cards := make([]string, 0, len(order.Cards))
	for _, c := range order.Cards {
		trimmed := strings.TrimSpace(c)
		if trimmed != "" {
			cards = append(cards, trimmed)
		}
	}
	return &UpstreamFulfillment{
		Type:    constants.FulfillmentTypeAuto,
		Status:  constants.FulfillmentStatusDelivered,
		Payload: strings.Join(cards, "\n"),
		DeliveryData: jsonmap.JSON{
			"cards":      cards,
			"order_sn":   strings.TrimSpace(order.OrderSN),
			"request_id": strings.TrimSpace(order.RequestID),
		},
		DeliveredAt: &now,
	}
}

func sanitizeDidipifaRequestID(traceID, orderNo string) string {
	raw := strings.TrimSpace(traceID)
	if raw == "" {
		raw = strings.TrimSpace(orderNo)
	}
	var b strings.Builder
	for i := 0; i < len(raw); i++ {
		ch := raw[i]
		isAllowed := (ch >= 'a' && ch <= 'z') ||
			(ch >= 'A' && ch <= 'Z') ||
			(ch >= '0' && ch <= '9') ||
			ch == '.' || ch == '_' || ch == ':' || ch == '-'
		if isAllowed {
			b.WriteByte(ch)
		}
	}
	cleaned := b.String()
	if len(cleaned) < 8 {
		cleaned = "dn-" + uuid.NewString()
	}
	if len(cleaned) > 100 {
		cleaned = cleaned[:100]
	}
	return cleaned
}

func extractUpstreamHTTPStatus(err error) int {
	if err == nil {
		return 0
	}
	if ue, ok := err.(*upstreamHTTPError); ok {
		return ue.Status
	}
	return 0
}

func isDidipifaNotFoundError(err error, code, targetCode string) bool {
	if strings.EqualFold(strings.TrimSpace(code), targetCode) {
		return true
	}
	return extractUpstreamHTTPStatus(err) == http.StatusNotFound
}
