package catalogproductbootstrap

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	categorydomain "github.com/dujiao-next/internal/modules/catalog/category/domain"
	categorygormstore "github.com/dujiao-next/internal/modules/catalog/category/infrastructure/gormstore"
	productapplication "github.com/dujiao-next/internal/modules/catalog/product/application"
	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"
	productgormstore "github.com/dujiao-next/internal/modules/catalog/product/store/gormstore"
	producthttp "github.com/dujiao-next/internal/modules/catalog/product/transport/http"
	productpresenter "github.com/dujiao-next/internal/modules/catalog/product/transport/presenter"
	contentcontract "github.com/dujiao-next/internal/modules/content/contract"
	"github.com/dujiao-next/internal/constants"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"

	"context"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type stubSortModeReader string

func (s stubSortModeReader) GetProductSortMode() string { return string(s) }

type stubRelatedPostReader struct{}

func (stubRelatedPostReader) ListPostsForProduct(context.Context, uint, int) ([]contentcontract.RelatedPost, error) {
	return nil, nil
}

func TestNewPublicHTTPSortsByPriceWhenConfigured(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open("file:public_http_sort_test?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&categorydomain.Category{}, &productdomain.Product{}, &productdomain.ProductSKU{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	cat := categorydomain.Category{ID: 1, Slug: "c1", NameJSON: jsonmap.JSON{"zh-CN": "c1"}, IsActive: true}
	if err := db.Create(&cat).Error; err != nil {
		t.Fatalf("create category: %v", err)
	}
	mk := func(slug string, sortOrder int, price int64) {
		p := productdomain.Product{
			CategoryID:       1,
			Slug:             slug,
			TitleJSON:        jsonmap.JSON{"zh-CN": slug},
			PriceAmount:      money.FromDecimal(decimal.NewFromInt(price)),
			StockDisplayMode: "exact",
			FulfillmentType:  constants.FulfillmentTypeManual,
			ManualStockTotal: 10,
			IsActive:         true,
			SortOrder:        sortOrder,
		}
		if err := db.Create(&p).Error; err != nil {
			t.Fatalf("create product: %v", err)
		}
		sku := productdomain.ProductSKU{
			ProductID:        p.ID,
			SKUCode:          "DEFAULT",
			PriceAmount:      money.FromDecimal(decimal.NewFromInt(price)),
			ManualStockTotal: 10,
			IsActive:         true,
		}
		if err := db.Create(&sku).Error; err != nil {
			t.Fatalf("create sku: %v", err)
		}
	}
	mk("p-top", 10, 999)
	mk("p-mid", 0, 50)
	mk("p-cheap", 0, 10)
	mk("p-pricy", 0, 100)

	prodStore := productgormstore.NewProductStore(db)
	catStore := categorygormstore.NewCategoryStore(db)
	readSvc := productapplication.NewService(productapplication.Options{
		Products:   prodStore,
		Categories: catStore,
	})

	handler := NewPublicHTTP(PublicHTTPDependencies{
		Products:     readSvc,
		RelatedPosts: stubRelatedPostReader{},
		SortMode:     stubSortModeReader("price_asc"),
	})

	r := gin.New()
	producthttp.RegisterPublicRoutes(r, handler)
	req := httptest.NewRequest(http.MethodGet, "/products?page=1&page_size=10", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Data []productpresenter.Product `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	want := []string{"p-top", "p-cheap", "p-mid", "p-pricy"}
	for i, w := range want {
		if resp.Data[i].Slug != w {
			t.Fatalf("resp[%d].Slug = %s, want %s", i, resp.Data[i].Slug, w)
		}
	}
}
