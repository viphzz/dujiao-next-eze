package upstream

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/dujiao-next/internal/constants"
	siteconnectiondomain "github.com/dujiao-next/internal/modules/siteconnection/domain"
)

func TestDidipifaAdapterPingListGetOrder(t *testing.T) {
	restore := SetRequestPacing(0, 0)
	defer restore()

	var capturedAuth string
	var capturedOrderReq map[string]interface{}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/account":
			_, _ = w.Write([]byte(`{"code":0,"message":"success","data":{"username":"demo_merchant","email":"demo@example.com","balance":"88.50"}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/goods":
			_, _ = w.Write([]byte(`{"code":0,"message":"success","data":[{"id":278,"name":"商品A","price":"32.00","stock":10,"buy_limit":0,"wholesale_prices":[]},{"id":320,"name":"商品B","price":"4.40","stock":0,"buy_limit":0,"wholesale_prices":[]},{"id":321,"name":"商品C","price":"9.90","stock":5,"buy_limit":0,"wholesale_prices":[]}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/goods/278":
			_, _ = w.Write([]byte(`{"code":0,"message":"success","data":{"id":278,"name":"商品A","price":"32.00","stock":10,"buy_limit":0,"wholesale_prices":[]}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/goods/999":
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"code":"GOODS_NOT_FOUND","message":"not found"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/orders":
			_ = json.NewDecoder(r.Body).Decode(&capturedOrderReq)
			_, _ = w.Write([]byte(`{"code":0,"message":"success","data":{"order_sn":"DD20261210001","request_id":"req-12345678","goods_id":278,"quantity":1,"amount":"32.00","balance":"56.50","status":"completed","cards":["card-line-1","card-line-2"],"replayed":false,"created_at":"2026-12-10 10:00:00"}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/orders/DD20261210001":
			_, _ = w.Write([]byte(`{"code":0,"message":"success","data":{"order_sn":"DD20261210001","request_id":"req-12345678","goods_id":278,"quantity":1,"amount":"32.00","balance":"56.50","status":"completed","cards":["card-line-1","card-line-2"]}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	adapter, err := NewAdapter(&siteconnectiondomain.Connection{
		BaseURL:   srv.URL + "/api/v1/",
		ApiKey:    "",
		ApiSecret: "fake_token_for_unit_test",
		Protocol:  constants.ConnectionProtocolDidipifa,
	}, "")
	if err != nil {
		t.Fatalf("NewAdapter failed: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	ping, err := adapter.Ping(ctx)
	if err != nil {
		t.Fatalf("Ping failed: %v", err)
	}
	if capturedAuth != "Bearer fake_token_for_unit_test" {
		t.Fatalf("unexpected auth header: %s", capturedAuth)
	}
	if ping.SiteName != "demo_merchant" || ping.Balance != "88.50" || ping.ProtocolVersion != "didipifa-v1" {
		t.Fatalf("unexpected ping result: %+v", ping)
	}

	cats, err := adapter.ListCategories(ctx)
	if err != nil || cats.Supported {
		t.Fatalf("expected unsupported categories, got %+v err=%v", cats, err)
	}

	page1, err := adapter.ListProducts(ctx, ListProductsOpts{Page: 1, PageSize: 2})
	if err != nil {
		t.Fatalf("ListProducts failed: %v", err)
	}
	if page1.Total != 3 || len(page1.Items) != 2 || page1.Items[1].SKUs[0].StockStatus != constants.ProductStockStatusOutOfStock {
		t.Fatalf("unexpected page1 result: %+v", page1)
	}

	if _, err := adapter.GetProduct(ctx, 999); !errors.Is(err, ErrUpstreamProductUnavailable) {
		t.Fatalf("expected ErrUpstreamProductUnavailable for 404 goods, got %v", err)
	}

	orderResp, err := adapter.CreateOrder(ctx, CreateUpstreamOrderReq{
		SKUID:             278,
		Quantity:          1,
		TraceID:           "req-12345678",
		DownstreamOrderNo: "DJ001",
	})
	if err != nil {
		t.Fatalf("CreateOrder failed: %v", err)
	}
	if !orderResp.OK || orderResp.OrderNo != "DD20261210001" || orderResp.Fulfillment == nil || orderResp.Fulfillment.Payload != "card-line-1\ncard-line-2" {
		t.Fatalf("unexpected CreateOrder response: %+v", orderResp)
	}
	if capturedOrderReq["request_id"] != "req-12345678" {
		t.Fatalf("unexpected captured request_id: %v", capturedOrderReq)
	}

	byNoAdapter, ok := adapter.(OrderByNoAdapter)
	if !ok {
		t.Fatalf("expected DidipifaAdapter to implement OrderByNoAdapter")
	}
	detail, err := byNoAdapter.GetOrderByNo(ctx, "DD20261210001")
	if err != nil || detail.Status != "completed" || detail.Fulfillment == nil || detail.Fulfillment.Payload != "card-line-1\ncard-line-2" {
		t.Fatalf("unexpected GetOrderByNo result: %+v err=%v", detail, err)
	}

	if err := adapter.CancelOrder(ctx, 1); !errors.Is(err, ErrUpstreamCancelNotAllowed) {
		t.Fatalf("expected ErrUpstreamCancelNotAllowed, got %v", err)
	}
}

func TestDidipifaLiveReadOnly(t *testing.T) {
	token := os.Getenv("DIDIPIFA_LIVE_TOKEN")
	if token == "" {
		t.Skip("DIDIPIFA_LIVE_TOKEN not set")
	}
	restore := SetRequestPacing(0, 0)
	defer restore()

	adapter, err := NewAdapter(&siteconnectiondomain.Connection{
		BaseURL:   "https://didipifa.net/api/v1",
		ApiKey:    "bearer",
		ApiSecret: token,
		Protocol:  constants.ConnectionProtocolDidipifa,
	}, "")
	if err != nil {
		t.Fatalf("NewAdapter failed: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	ping, err := adapter.Ping(ctx)
	if err != nil {
		t.Fatalf("live Ping failed: %v", err)
	}
	t.Logf("Ping OK: site=%s protocol=%s balance=%s currency=%s", ping.SiteName, ping.ProtocolVersion, ping.Balance, ping.Currency)

	listRes, err := adapter.ListProducts(ctx, ListProductsOpts{Page: 1, PageSize: 5})
	if err != nil {
		t.Fatalf("live ListProducts failed: %v", err)
	}
	if listRes.Total == 0 || len(listRes.Items) == 0 {
		t.Fatalf("expected non-empty live goods list, got total=%d len=%d", listRes.Total, len(listRes.Items))
	}
	t.Logf("ListProducts OK: total=%d first_id=%d first_title=%v", listRes.Total, listRes.Items[0].ID, listRes.Items[0].Title["zh-CN"])

	prod, err := adapter.GetProduct(ctx, listRes.Items[0].ID)
	if err != nil {
		t.Fatalf("live GetProduct(%d) failed: %v", listRes.Items[0].ID, err)
	}
	if len(prod.SKUs) != 1 || prod.FulfillmentType != constants.FulfillmentTypeAuto {
		t.Fatalf("unexpected GetProduct result: %+v", prod)
	}
	t.Logf("GetProduct OK: id=%d price=%s stock=%d", prod.ID, prod.PriceAmount, prod.SKUs[0].StockQuantity)
}
