package seo

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/dujiao-next/internal/app/container"
	"github.com/dujiao-next/internal/bootstrap/database/migrations"
	"github.com/dujiao-next/internal/config"
	"github.com/dujiao-next/internal/constants"
	"github.com/dujiao-next/internal/logger"
	categorydomain "github.com/dujiao-next/internal/modules/catalog/category/domain"
	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"
	contentdomain "github.com/dujiao-next/internal/modules/content/domain"
	"github.com/dujiao-next/internal/platform/database/gormdb"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/dujiao-next/internal/web"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

func TestApplySEOMetaToHTML_InjectsProductMetaAndSummary(t *testing.T) {
	baseHTML := []byte(`<!doctype html>
<html lang="en">
<head>
  <meta charset="UTF-8" />
  <title></title>
</head>
<body>
  <div id="app"></div>
</body>
</html>`)

	meta := PageMeta{
		Lang:        "zh-CN",
		Title:       "ChatGPT Plus - EasyStore",
		Description: "Instant delivery ChatGPT Plus",
		Keywords:    "chatgpt,plus",
		Canonical:   "https://eze.ee/products/chatgpt-plus",
		OGType:      "product",
		Image:       "https://eze.ee/uploads/p1.png",
		Robots:      "index, follow",
		BodyHTML:    RenderSemanticSummary("ChatGPT Plus", "Instant delivery ChatGPT Plus", "111.00 CNY"),
		JSONLDList: []map[string]interface{}{
			{
				"@context": "https://schema.org",
				"@type":    "Product",
				"name":     "ChatGPT Plus",
			},
			{
				"@context": "https://schema.org",
				"@type":    "BreadcrumbList",
			},
		},
	}

	out := string(ApplySEOMetaToHTML(baseHTML, meta))
	for _, want := range []string{
		`<html lang="zh-CN">`,
		"<title>ChatGPT Plus - EasyStore</title>",
		`name="description" content="Instant delivery ChatGPT Plus"`,
		`name="keywords" content="chatgpt,plus"`,
		`rel="canonical" href="https://eze.ee/products/chatgpt-plus"`,
		`property="og:type" content="product"`,
		`property="og:image" content="https://eze.ee/uploads/p1.png"`,
		`"@type":"Product"`,
		`"@type":"BreadcrumbList"`,
		`ChatGPT Plus</h1>`,
		`111.00 CNY</p>`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected output to contain %q\noutput:\n%s", want, out)
		}
	}
	for _, forbidden := range []string{`left:-9999px`, `aria-hidden="true"`} {
		if strings.Contains(out, forbidden) {
			t.Fatalf("output must not contain hidden-text pattern %q\noutput:\n%s", forbidden, out)
		}
	}
}

func TestDetectPreferredLocale_RespectsPrimaryLanguage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cases := []struct {
		header string
		want   string
	}{
		{"", "zh-CN"},
		{"zh-CN,zh;q=0.9,en;q=0.8", "zh-CN"},
		{"zh-TW,zh;q=0.9,en;q=0.8", "zh-TW"},
		{"zh-HK,en;q=0.8", "zh-TW"},
		{"en-US,en;q=0.9,zh-CN;q=0.8", "en-US"},
	}
	for _, tc := range cases {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/", nil)
		if tc.header != "" {
			c.Request.Header.Set("Accept-Language", tc.header)
		}
		if got := detectPreferredLocale(c); got != tc.want {
			t.Fatalf("Accept-Language=%q -> %q, want %q", tc.header, got, tc.want)
		}
	}
}

func newMemorySEOContainer(t *testing.T) (*container.Container, *gorm.DB) {
	t.Helper()
	originalDB, originalLog := gormdb.DB, logger.L
	t.Cleanup(func() { gormdb.DB, logger.L = originalDB, originalLog })
	logger.L = zap.NewNop()
	if err := gormdb.InitDB("sqlite", ":memory:", gormdb.DBPoolConfig{MaxOpenConns: 1, MaxIdleConns: 1}, "release"); err != nil {
		t.Fatalf("init sqlite: %v", err)
	}
	sqlDB, err := gormdb.DB.DB()
	if err != nil {
		t.Fatalf("sql db: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := migrations.AutoMigrate(); err != nil {
		t.Fatalf("auto migrate: %v", err)
	}

	cfg := &config.Config{}
	cfg.App.SecretKey = t.Name()
	cfg.Web.AdminPath = "/admin"
	c, err := container.NewContainer(cfg)
	if err != nil {
		t.Fatalf("new container: %v", err)
	}

	_, _ = c.SettingRepo.Upsert(constants.SettingKeySiteConfig, jsonmap.JSON{
		"brand": map[string]interface{}{
			"site_name": "EasyStore",
			"site_url":  "https://eze.ee",
			"site_logo": "/uploads/logo.png",
		},
		"seo": map[string]interface{}{
			"title":       map[string]interface{}{"zh-CN": "EasyStore - AI会员代充与海外数字账号平台"},
			"description": map[string]interface{}{"zh-CN": "24小时自动发货数字商品平台"},
			"keywords":    map[string]interface{}{"zh-CN": "ChatGPT,Telegram"},
		},
		"currency": "CNY",
	})

	cat := categorydomain.Category{Slug: "chatgpt", NameJSON: jsonmap.JSON{"zh-CN": "ChatGPT官方直冲"}, IsActive: true}
	if err := gormdb.DB.Create(&cat).Error; err != nil {
		t.Fatalf("create cat: %v", err)
	}
	prod := productdomain.Product{
		CategoryID:       cat.ID,
		Slug:             "chatgpt-plus",
		TitleJSON:        jsonmap.JSON{"zh-CN": "ChatGPT Plus 1个月直冲"},
		DescriptionJSON:  jsonmap.JSON{"zh-CN": "官方正价代充"},
		SeoMetaJSON:      jsonmap.JSON{"description": map[string]interface{}{"zh-CN": "独立SEO描述"}},
		PriceAmount:      money.FromDecimal(decimal.NewFromInt(130)),
		FulfillmentType:  constants.FulfillmentTypeManual,
		ManualStockTotal: 10,
		IsActive:         true,
	}
	if err := gormdb.DB.Create(&prod).Error; err != nil {
		t.Fatalf("create prod: %v", err)
	}
	blogPost := contentdomain.Post{
		Slug:        "guide-1",
		Type:        constants.PostTypeBlog,
		TitleJSON:   jsonmap.JSON{"zh-CN": "教程文章"},
		SummaryJSON: jsonmap.JSON{"zh-CN": "教程摘要"},
		IsPublished: true,
	}
	noticePost := contentdomain.Post{
		Slug:        "short-notice",
		Type:        constants.PostTypeNotice,
		TitleJSON:   jsonmap.JSON{"zh-CN": "临时公告"},
		IsPublished: true,
	}
	_ = gormdb.DB.Create(&blogPost).Error
	_ = gormdb.DB.Create(&noticePost).Error

	return c, gormdb.DB
}

func mapUserFS(baseHTML []byte) fstest.MapFS {
	return fstest.MapFS{
		"index.html": &fstest.MapFile{Data: baseHTML},
	}
}

func TestUserSEOHook_StatusCodesAndStructuredData(t *testing.T) {
	gin.SetMode(gin.TestMode)
	baseHTML := []byte(`<!doctype html><html lang="en"><head><title></title></head><body><div id="app"></div></body></html>`)
	r := gin.New()
	c, _ := newMemorySEOContainer(t)
	if err := web.RegisterUserWithHook(r, mapUserFS(baseHTML), NewUserSEOHook(c)); err != nil {
		t.Fatalf("RegisterUserWithHook: %v", err)
	}

	// 1. Homepage: uses seo.title, has WebSite & Organization JSON-LD, internal links
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("home status = %d, want 200", w.Code)
	}
	body := w.Body.String()
	for _, want := range []string{
		`<html lang="zh-CN">`,
		`<title>EasyStore - AI会员代充与海外数字账号平台</title>`,
		`"@type":"WebSite"`,
		`"@type":"Organization"`,
		`href="/categories/chatgpt"`,
		`href="/products/chatgpt-plus"`,
		`href="/blog/guide-1"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("home body missing %q\n%s", want, body)
		}
	}

	// 2. Non-existent routes return real 404 + noindex
	for _, missing := range []string{
		"/this-does-not-exist",
		"/products/nonexistent",
		"/categories/nonexistent",
		"/blog/nonexistent",
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, missing, nil))
		if w.Code != http.StatusNotFound {
			t.Fatalf("%s status = %d, want 404", missing, w.Code)
		}
		b := w.Body.String()
		if !strings.Contains(b, `name="robots" content="noindex, nofollow"`) {
			t.Fatalf("%s missing noindex, nofollow\n%s", missing, b)
		}
		if strings.Contains(b, `rel="canonical"`) {
			t.Fatalf("%s 404 page should not emit canonical\n%s", missing, b)
		}
	}

	// 3. Product detail emits availability, brand, sku, BreadcrumbList
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/products/chatgpt-plus", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("product status = %d, want 200", w.Code)
	}
	pb := w.Body.String()
	for _, want := range []string{
		`https://schema.org/InStock`,
		`"sku":"chatgpt-plus"`,
		`"@type":"Brand"`,
		`"@type":"BreadcrumbList"`,
		`content="独立SEO描述"`,
	} {
		if !strings.Contains(pb, want) {
			t.Fatalf("product body missing %q\n%s", want, pb)
		}
	}

	// 4. Notice post detail returns 200 + noindex, follow
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/blog/short-notice", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("notice detail status = %d, want 200", w.Code)
	}
	if !strings.Contains(w.Body.String(), `name="robots" content="noindex, follow"`) {
		t.Fatalf("notice detail should emit noindex, follow\n%s", w.Body.String())
	}

	// 5. Functional route returns 200 + noindex, nofollow
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/cart", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("/cart status = %d, want 200", w.Code)
	}
	if !strings.Contains(w.Body.String(), `name="robots" content="noindex, nofollow"`) {
		t.Fatalf("/cart should emit noindex, nofollow\n%s", w.Body.String())
	}
}
