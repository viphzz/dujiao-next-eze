package application

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/dujiao-next/internal/constants"
	mappingcontract "github.com/dujiao-next/internal/modules/catalog/mapping/contract"
	mappingdomain "github.com/dujiao-next/internal/modules/catalog/mapping/domain"
	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"
	settingsintegration "github.com/dujiao-next/internal/modules/settings/schema/integration"
	siteconnectiondomain "github.com/dujiao-next/internal/modules/siteconnection/domain"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/dujiao-next/internal/upstream"

	"github.com/shopspring/decimal"
)

// fakeSettingsProvider 以固定同步间隔实现 SettingsProvider。
type fakeSettingsProvider struct {
	interval                   time.Duration
	onlyImportedCategoriesOnly bool
}

func (f fakeSettingsProvider) GetUpstreamSyncConfig(fallbackInterval string) (settingsintegration.UpstreamSyncConfig, error) {
	cfg := settingsintegration.DefaultUpstreamSyncConfig()
	cfg.IntervalMinutes = int(f.interval / time.Minute)
	return cfg, nil
}

func (f fakeSettingsProvider) GetUpstreamSyncInterval(fallbackInterval string) (time.Duration, error) {
	return f.interval, nil
}

func (f fakeSettingsProvider) UpstreamNotifyOnlyImportedCategories() bool {
	return f.onlyImportedCategoriesOnly
}

func TestComputeFullSyncIntervalFloorsAt24h(t *testing.T) {
	svc := &Service{settings: fakeSettingsProvider{interval: 5 * time.Minute}}

	// 5m 同步间隔 × 3 = 15m < 24h，期望落到 24h floor
	got := svc.computeFullSyncInterval()
	if got != fullSyncIntervalFloor {
		t.Fatalf("expected floor=24h, got %v", got)
	}
}

func TestComputeFullSyncIntervalScalesWithLongInterval(t *testing.T) {
	svc := &Service{settings: fakeSettingsProvider{interval: 12 * time.Hour}}

	// 12h * 3 = 36h，应使用 scaled 值
	got := svc.computeFullSyncInterval()
	want := 36 * time.Hour
	if got != want {
		t.Fatalf("expected %v, got %v", want, got)
	}
}

func TestComputeFullSyncIntervalWithoutSettings(t *testing.T) {
	svc := &Service{}
	got := svc.computeFullSyncInterval()
	if got != fullSyncIntervalFloor {
		t.Fatalf("expected floor when settings=nil, got %v", got)
	}
}

// failingCategoryAdapter 让分类接口直接报错，商品接口正常返回。
type failingCategoryAdapter struct {
	upstream.Adapter
	product *upstream.UpstreamProduct
}

func (a failingCategoryAdapter) ListCategories(_ context.Context) (*upstream.CategoryListResult, error) {
	return nil, errors.New("upstream category endpoint timed out")
}

func (a failingCategoryAdapter) GetProduct(_ context.Context, _ uint) (*upstream.UpstreamProduct, error) {
	return a.product, nil
}

type staticConnectionProvider struct {
	conn    *siteconnectiondomain.Connection
	adapter upstream.Adapter
}

func (p staticConnectionProvider) GetByID(_ uint) (*siteconnectiondomain.Connection, error) {
	return p.conn, nil
}

func (p staticConnectionProvider) GetAdapter(_ *siteconnectiondomain.Connection) (upstream.Adapter, error) {
	return p.adapter, nil
}

type staticMappingRepo struct {
	mappingcontract.MappingRepository
	mapping *mappingdomain.Mapping
}

func (r staticMappingRepo) GetByID(_ uint) (*mappingdomain.Mapping, error) {
	return r.mapping, nil
}

func (r staticMappingRepo) Update(_ *mappingdomain.Mapping) error {
	return nil
}

// recordingSKURepo 记录被写回的 SKU，用来断言价格没被动过。
type recordingSKURepo struct {
	mappingcontract.SKURepository
	updates []*productdomain.ProductSKU
}

func (r *recordingSKURepo) Update(item *productdomain.ProductSKU) error {
	copied := *item
	r.updates = append(r.updates, &copied)
	return nil
}

func (r *recordingSKURepo) GetByID(_ uint) (*productdomain.ProductSKU, error) {
	return &productdomain.ProductSKU{ID: 1, PriceAmount: money.FromDecimal(decimal.NewFromInt(100))}, nil
}

func (r *recordingSKURepo) ListByProduct(uint, bool) ([]productdomain.ProductSKU, error) {
	return nil, nil
}

// 分类接口报错时，已启用自动同步价格的商品售价必须保持不变。
// 这是修复前最危险的行为：拿不到父分类就退回连接默认加价（可能是 0%），
// 把「父分类 +50%」的商品按成本价写回数据库。
// 同时不能返回错误：库存同步与上下架判断必须照常进行（与 SyncConnectionStock 一致）。
func TestSyncProductKeepsPriceWhenCategoryTreeUnavailable(t *testing.T) {
	markups := jsonmap.JSON{"1": float64(50)}
	conn := &siteconnectiondomain.Connection{
		ID:                 1,
		ExchangeRate:       decimal.NewFromInt(1),
		PriceMarkupPercent: decimal.Zero,
		CategoryMarkups:    markups,
		AutoSyncPrice:      true,
	}
	mapping := &mappingdomain.Mapping{ID: 1, ConnectionID: 1, LocalProductID: 10, UpstreamProductID: 20}
	adapter := failingCategoryAdapter{product: &upstream.UpstreamProduct{
		ID:          20,
		CategoryID:  2, // 自身没配加价，需要向父分类 1 继承 50%
		IsActive:    true,
		PriceAmount: "10",
	}}
	skus := &recordingSKURepo{}
	svc := &Service{
		mappings:    staticMappingRepo{mapping: mapping},
		connections: staticConnectionProvider{conn: conn, adapter: adapter},
		products:    staticProductRepo{},
		skus:        skus,
		skuMappings: &recordingSKUMappingRepo{},
	}

	if err := svc.SyncProduct(1); err != nil {
		t.Fatalf("category tree failure must not abort the sync, got %v", err)
	}
	if len(skus.updates) != 0 {
		t.Fatalf("price must not be written when the category tree is unavailable, got %d SKU updates", len(skus.updates))
	}
}

// 分类接口报错时，上游已下架的商品仍要被停用——这一步不能因为拿不到分类树而被跳过。
func TestSyncProductStillMarksInactiveWhenCategoryTreeUnavailable(t *testing.T) {
	conn := &siteconnectiondomain.Connection{
		ID:                 1,
		ExchangeRate:       decimal.NewFromInt(1),
		PriceMarkupPercent: decimal.Zero,
		CategoryMarkups:    jsonmap.JSON{"1": float64(50)},
		AutoSyncPrice:      true,
	}
	mapping := &mappingdomain.Mapping{ID: 1, ConnectionID: 1, LocalProductID: 10, UpstreamProductID: 20}
	adapter := failingCategoryAdapter{product: &upstream.UpstreamProduct{
		ID:         20,
		CategoryID: 2,
		IsActive:   false,
	}}
	mappings := &recordingMappingRepo{mapping: mapping}
	svc := &Service{
		mappings:    mappings,
		connections: staticConnectionProvider{conn: conn, adapter: adapter},
		products:    staticProductRepo{},
		skus:        &recordingSKURepo{},
		skuMappings: &recordingSKUMappingRepo{},
	}

	if err := svc.SyncProduct(1); err != nil {
		t.Fatalf("inactive product must be handled even without a category tree, got %v", err)
	}
	if mapping.UpstreamStatus != mappingdomain.UpstreamStatusInactive {
		t.Fatalf("upstream status = %q, want inactive", mapping.UpstreamStatus)
	}
}

// 关闭「自动同步价格」时，上游新增的 SKU 仍要按父分类的加价建出来，
// 不能按连接默认加价（这里是 0%）写成一个错价的已上架 SKU。
func TestSyncProductNewSKUUsesParentCategoryMarkupWhenAutoSyncDisabled(t *testing.T) {
	// 父分类 1 配 50%，分类 2 没配；商品属于分类 2。
	conn := &siteconnectiondomain.Connection{
		ID:                 1,
		ExchangeRate:       decimal.NewFromInt(1),
		PriceMarkupPercent: decimal.Zero,
		CategoryMarkups:    jsonmap.JSON{"1": float64(50)},
		AutoSyncPrice:      false,
		PriceRoundingMode:  "none",
	}
	mapping := &mappingdomain.Mapping{ID: 1, ConnectionID: 1, LocalProductID: 10, UpstreamProductID: 20}
	adapter := &parentCategoryAdapter{product: &upstream.UpstreamProduct{
		ID:          20,
		CategoryID:  2,
		IsActive:    true,
		PriceAmount: "10",
		SKUs:        []upstream.UpstreamSKU{{ID: 99, SKUCode: "NEW", PriceAmount: "10", IsActive: true}},
	}}
	skus := &creatingSKURepo{}
	svc := &Service{
		mappings:    staticMappingRepo{mapping: mapping},
		connections: staticConnectionProvider{conn: conn, adapter: adapter},
		products:    staticProductRepo{},
		skus:        skus,
		skuMappings: &recordingSKUMappingRepo{},
	}

	if err := svc.SyncProduct(1); err != nil {
		t.Fatalf("sync failed: %v", err)
	}
	if len(skus.created) != 1 {
		t.Fatalf("expected the new SKU to be created, got %d", len(skus.created))
	}
	// 成本 10 × (1 + 50%) = 15
	if got := skus.created[0].PriceAmount.String(); got != "15.00" {
		t.Fatalf("new SKU price = %s, want 15.00 (parent category markup 50%%)", got)
	}
}

// parentCategoryAdapter 返回「分类 2 的父分类是 1」的分类树，商品接口正常返回。
type parentCategoryAdapter struct {
	upstream.Adapter
	product *upstream.UpstreamProduct
}

func (a *parentCategoryAdapter) ListCategories(_ context.Context) (*upstream.CategoryListResult, error) {
	return &upstream.CategoryListResult{
		Supported: true,
		Categories: []upstream.UpstreamCategory{
			{ID: 1, Name: jsonmap.JSON{"zh-CN": "游戏"}},
			{ID: 2, ParentID: 1, Name: jsonmap.JSON{"zh-CN": "子类"}},
		},
	}, nil
}

func (a *parentCategoryAdapter) GetProduct(_ context.Context, _ uint) (*upstream.UpstreamProduct, error) {
	return a.product, nil
}

// creatingSKURepo 记录被创建的新 SKU。
type creatingSKURepo struct {
	mappingcontract.SKURepository
	created []*productdomain.ProductSKU
}

func (r *creatingSKURepo) Create(item *productdomain.ProductSKU) error {
	copied := *item
	copied.ID = uint(len(r.created) + 100)
	r.created = append(r.created, &copied)
	return nil
}

func (r *creatingSKURepo) GetByID(_ uint) (*productdomain.ProductSKU, error) {
	return nil, nil
}

// recordingSKUMappingRepo 接受新映射写入，不关心内容。
type recordingSKUMappingRepo struct {
	mappingcontract.SKUMappingRepository
}

func (r *recordingSKUMappingRepo) ListByProductMapping(_ uint) ([]mappingdomain.SKUMapping, error) {
	return nil, nil
}

func (r *recordingSKUMappingRepo) Create(_ *mappingdomain.SKUMapping) error {
	return nil
}

// staticProductRepo 返回一个固定的本地商品，供 SyncProduct 走完商品同步阶段。
type staticProductRepo struct {
	mappingcontract.ProductRepository
}

func (staticProductRepo) GetByID(_ string) (*productdomain.Product, error) {
	return &productdomain.Product{ID: 10}, nil
}

func (staticProductRepo) Update(_ *productdomain.Product) error {
	return nil
}

// recordingMappingRepo 把映射状态更新记录下来。
type recordingMappingRepo struct {
	mappingcontract.MappingRepository
	mapping *mappingdomain.Mapping
}

func (r *recordingMappingRepo) GetByID(_ uint) (*mappingdomain.Mapping, error) {
	return r.mapping, nil
}

func (r *recordingMappingRepo) Update(item *mappingdomain.Mapping) error {
	r.mapping = item
	return nil
}

// unsupportedCategoryAdapter 模拟分类接口 404：适配器返回 Supported=false 的空列表而不是错误。
type unsupportedCategoryAdapter struct{ upstream.Adapter }

func (unsupportedCategoryAdapter) ListCategories(_ context.Context) (*upstream.CategoryListResult, error) {
	return &upstream.CategoryListResult{Supported: false}, nil
}

// 配了分类加价时，「上游不支持分类」不能当成一棵空树，否则子分类商品会按默认加价改价。
func TestUpstreamCategoryParentsRejectsUnsupportedUpstream(t *testing.T) {
	conn := &siteconnectiondomain.Connection{ID: 1, CategoryMarkups: jsonmap.JSON{"1": float64(50)}}
	if _, ok := (&Service{}).upstreamCategoryParents(context.Background(), unsupportedCategoryAdapter{}, conn); ok {
		t.Fatal("expected ok=false when upstream does not support categories")
	}
}

type stubChangeLogRepo struct {
	created []*mappingdomain.UpstreamChangeLog
}

func (s *stubChangeLogRepo) CreateChangeLog(log *mappingdomain.UpstreamChangeLog) error {
	s.created = append(s.created, log)
	return nil
}

func (s *stubChangeLogRepo) GetChangeLogByID(uint) (*mappingdomain.UpstreamChangeLog, error) {
	return nil, nil
}
func (s *stubChangeLogRepo) UpdateChangeLog(*mappingdomain.UpstreamChangeLog) error { return nil }
func (s *stubChangeLogRepo) HasNewProductChangeLog(connectionID, upstreamProductID uint) (bool, error) {
	for _, item := range s.created {
		if item.ConnectionID == connectionID && item.UpstreamProductID == upstreamProductID && item.ChangeType == mappingdomain.UpstreamChangeTypeNewProduct {
			return true, nil
		}
	}
	return false, nil
}
func (s *stubChangeLogRepo) HasSimilarChangeLog(uint, string) (bool, error)  { return false, nil }
func (s *stubChangeLogRepo) GetMaxKnownUpstreamProductID(uint) (uint, error) { return 100, nil }

func (s *stubChangeLogRepo) ListChangeLogs(mappingcontract.UpstreamChangeLogFilter) ([]mappingdomain.UpstreamChangeLog, int64, error) {
	return nil, 0, nil
}

func (s *stubChangeLogRepo) MarkChangeLogsRead([]uint) error { return nil }
func (s *stubChangeLogRepo) MarkChangeLogsReadByConnection(uint, []uint) error {
	return nil
}
func (s *stubChangeLogRepo) CountUnreadChangeLogs() (int64, error) {
	return int64(len(s.created)), nil
}
func (s *stubChangeLogRepo) CountUnreadChangeLogsFiltered(bool) (int64, error) {
	return int64(len(s.created)), nil
}
func (s *stubChangeLogRepo) CountUnreadChangeLogsByNotify(onlyNotifyMatched bool) (int64, error) {
	if !onlyNotifyMatched {
		return int64(len(s.created)), nil
	}
	var count int64
	for _, item := range s.created {
		if item.NotifyMatched {
			count++
		}
	}
	return count, nil
}
func (s *stubChangeLogRepo) SummarizeChangeLogsByConnection() ([]mappingdomain.UpstreamChangeLogConnectionSummary, error) {
	return nil, nil
}

type stubChangeNotifier struct {
	sent []mappingcontract.UpstreamChangeNotification
}

func (s *stubChangeNotifier) NotifyUpstreamProductChange(input mappingcontract.UpstreamChangeNotification) error {
	s.sent = append(s.sent, input)
	return nil
}

func TestCollectAndRecordUpstreamChanges(t *testing.T) {
	mapping := &mappingdomain.Mapping{
		ID:                      9,
		ConnectionID:            2,
		LocalProductID:          100,
		UpstreamProductID:       500,
		UpstreamFulfillmentType: "auto",
		UpstreamTitleJSON:       jsonmap.JSON{"zh-CN": "旧标题"},
		UpstreamStatus:          mappingdomain.UpstreamStatusActive,
	}
	localProduct := &productdomain.Product{
		ID:        100,
		TitleJSON: jsonmap.JSON{"zh-CN": "旧标题"},
	}
	upProduct := &upstream.UpstreamProduct{
		ID:              500,
		Title:           jsonmap.JSON{"zh-CN": "新标题"},
		FulfillmentType: "manual",
		IsActive:        true,
	}

	changes := collectUpstreamProductBaseChanges(mapping, localProduct, upProduct)
	if len(changes) != 2 {
		t.Fatalf("expected 2 base changes (title + fulfillment), got %d: %+v", len(changes), changes)
	}

	skuMapping := &mappingdomain.SKUMapping{
		ID:               1,
		UpstreamSKUID:    88,
		UpstreamIsActive: true,
		UpstreamPrice:    money.FromDecimal(decimal.NewFromInt(10)),
	}
	localSKU := &productdomain.ProductSKU{
		ID:          10,
		PriceAmount: money.FromDecimal(decimal.NewFromInt(12)),
	}
	newLocal := decimal.NewFromInt(15)
	skuChanges := collectUpstreamSKUChanges(skuMapping, localSKU, upstream.UpstreamSKU{
		ID:          88,
		PriceAmount: "12.50",
		IsActive:    false,
	}, decimal.RequireFromString("12.50"), &newLocal)
	if len(skuChanges) != 2 {
		t.Fatalf("expected 2 sku changes (status + price), got %d: %+v", len(skuChanges), skuChanges)
	}
	changes = append(changes, skuChanges...)

	logRepo := &stubChangeLogRepo{}
	notifier := &stubChangeNotifier{}
	svc := &Service{changeLogs: logRepo, notifier: notifier}
	svc.recordUpstreamChanges(mapping, &siteconnectiondomain.Connection{ID: 2, Name: "上游A"}, localProduct, upProduct, changes, true, false)

	if len(logRepo.created) != 1 || len(notifier.sent) != 1 {
		t.Fatalf("expected 1 change log and 1 notification, got logs=%d sent=%d", len(logRepo.created), len(notifier.sent))
	}
	if logRepo.created[0].ChangeType != mappingdomain.UpstreamChangeTypeMixed {
		t.Fatalf("expected change type mixed, got %s", logRepo.created[0].ChangeType)
	}
	if logRepo.created[0].SyncStatus != mappingdomain.UpstreamSyncStatusSynced {
		t.Fatalf("expected sync status synced, got %s", logRepo.created[0].SyncStatus)
	}
	if notifier.sent[0].ConnectionName != "上游A" {
		t.Fatalf("unexpected connection name: %s", notifier.sent[0].ConnectionName)
	}
}

type newProductFilterMappingRepo struct {
	mappingcontract.MappingRepository
	mappedIDs         []uint
	importedCatIDs    []uint
	mappingByID       map[uint]*mappingdomain.Mapping
	updatedMappingIDs []uint
}

func (r *newProductFilterMappingRepo) ListUpstreamIDsByConnection(uint) ([]uint, error) {
	return r.mappedIDs, nil
}

func (r *newProductFilterMappingRepo) ListUpstreamCategoryIDsByConnection(uint) ([]uint, error) {
	return r.importedCatIDs, nil
}

func (r *newProductFilterMappingRepo) GetByID(id uint) (*mappingdomain.Mapping, error) {
	if r.mappingByID != nil {
		return r.mappingByID[id], nil
	}
	return nil, nil
}

func (r *newProductFilterMappingRepo) Update(m *mappingdomain.Mapping) error {
	if m != nil {
		r.updatedMappingIDs = append(r.updatedMappingIDs, m.ID)
	}
	return nil
}

type quickUpdateRecordingProductRepo struct {
	mappingcontract.ProductRepository
	updates []map[string]interface{}
}

func (r *quickUpdateRecordingProductRepo) QuickUpdate(_ string, fields map[string]interface{}) error {
	r.updates = append(r.updates, fields)
	return nil
}

type editableChangeLogRepo struct {
	stubChangeLogRepo
	byID map[uint]*mappingdomain.UpstreamChangeLog
}

func (r *editableChangeLogRepo) GetChangeLogByID(id uint) (*mappingdomain.UpstreamChangeLog, error) {
	return r.byID[id], nil
}

func (r *editableChangeLogRepo) UpdateChangeLog(log *mappingdomain.UpstreamChangeLog) error {
	if r.byID == nil {
		r.byID = map[uint]*mappingdomain.UpstreamChangeLog{}
	}
	r.byID[log.ID] = log
	return nil
}

func TestDetectNewUpstreamProductsPerConnectionMonitorAndNotifyRules(t *testing.T) {
	logRepo := &stubChangeLogRepo{}
	notifier := &stubChangeNotifier{}
	mapRepo := &newProductFilterMappingRepo{
		mappedIDs:      []uint{10},
		importedCatIDs: []uint{100},
	}
	svc := &Service{
		mappings:   mapRepo,
		changeLogs: logRepo,
		notifier:   notifier,
	}

	catMap := map[uint]upstream.UpstreamCategory{
		100: {ID: 100, Name: jsonmap.JSON{"zh-CN": "AI 会员"}},
		101: {ID: 101, ParentID: 100, Name: jsonmap.JSON{"zh-CN": "ChatGPT"}},
		200: {ID: 200, Name: jsonmap.JSON{"zh-CN": "海外流媒体"}},
	}
	upProducts := map[uint]upstream.UpstreamProduct{
		201: {ID: 201, CategoryID: 101, Title: jsonmap.JSON{"zh-CN": "GPT Plus"}, IsActive: true},
		202: {ID: 202, CategoryID: 200, Title: jsonmap.JSON{"zh-CN": "Netflix 4K"}, IsActive: true},
	}

	// Case 1: 监控接收全部，通知中心仅勾选 100（含子分类 101）
	conn := &siteconnectiondomain.Connection{
		ID:                 1,
		Name:               "上游站A",
		MonitorReceiveMode: "all",
		NotifyPushMode:     "selected_categories",
		NotifyCategoryIDs:  []uint{100},
	}
	svc.detectNewUpstreamProducts(1, conn, upProducts, catMap, false)

	if len(logRepo.created) != 2 {
		t.Fatalf("expected both categories recorded in change logs for monitor, got %d", len(logRepo.created))
	}
	if len(notifier.sent) != 1 {
		t.Fatalf("expected only 1 notification for selected notify category 100, got %d", len(notifier.sent))
	}
	if notifier.sent[0].UpstreamProductID != 201 || notifier.sent[0].CategoryName != "ChatGPT" {
		t.Fatalf("unexpected notification payload: %+v", notifier.sent[0])
	}
	var matched201, matched202 bool
	for _, rec := range logRepo.created {
		if rec.UpstreamProductID == 201 {
			matched201 = rec.NotifyMatched
		}
		if rec.UpstreamProductID == 202 {
			matched202 = rec.NotifyMatched
		}
	}
	if !matched201 || matched202 {
		t.Fatalf("expected NotifyMatched 201=true, 202=false; got 201=%v 202=%v", matched201, matched202)
	}

	// Case 2: 监控仅接收 100，200 不写入监控记录也不通知
	logRepo2 := &stubChangeLogRepo{}
	notifier2 := &stubChangeNotifier{}
	svc2 := &Service{mappings: mapRepo, changeLogs: logRepo2, notifier: notifier2}
	svc2.detectNewUpstreamProducts(1, &siteconnectiondomain.Connection{
		ID:                 2,
		Name:               "上游站B",
		MonitorReceiveMode: "selected_categories",
		MonitorCategoryIDs: []uint{100},
		NotifyPushMode:     "all",
	}, upProducts, catMap, false)
	if len(logRepo2.created) != 1 || logRepo2.created[0].UpstreamProductID != 201 {
		t.Fatalf("expected only category 100 subtree in monitor, got %+v", logRepo2.created)
	}
	if len(notifier2.sent) != 1 || notifier2.sent[0].UpstreamProductID != 201 {
		t.Fatalf("expected 1 notification, got %+v", notifier2.sent)
	}

	// Case 3: 监控暂停接收 none
	logRepo3 := &stubChangeLogRepo{}
	notifier3 := &stubChangeNotifier{}
	svc3 := &Service{mappings: mapRepo, changeLogs: logRepo3, notifier: notifier3}
	svc3.detectNewUpstreamProducts(1, &siteconnectiondomain.Connection{
		ID:                 3,
		Name:               "上游站C",
		MonitorReceiveMode: "none",
		NotifyPushMode:     "all",
	}, upProducts, catMap, false)
	if len(logRepo3.created) != 0 || len(notifier3.sent) != 0 {
		t.Fatalf("expected 0 logs and 0 notifications when monitor is none, got logs=%d sent=%d", len(logRepo3.created), len(notifier3.sent))
	}
}

func TestRollbackNewProductChangeLogDeactivatesProductAndMapping(t *testing.T) {
	mappingObj := &mappingdomain.Mapping{ID: 77, LocalProductID: 555, IsActive: true}
	logItem := &mappingdomain.UpstreamChangeLog{
		ID:                88,
		MappingID:         77,
		LocalProductID:    555,
		UpstreamProductID: 9001,
		ChangeType:        mappingdomain.UpstreamChangeTypeNewProduct,
		SyncStatus:        mappingdomain.UpstreamSyncStatusImported,
	}
	logRepo := &editableChangeLogRepo{byID: map[uint]*mappingdomain.UpstreamChangeLog{88: logItem}}
	prodRepo := &quickUpdateRecordingProductRepo{}
	mapRepo := &newProductFilterMappingRepo{mappingByID: map[uint]*mappingdomain.Mapping{77: mappingObj}}
	svc := &Service{
		changeLogs: logRepo,
		products:   prodRepo,
		mappings:   mapRepo,
	}

	if err := svc.RollbackFromChangeLog(88); err != nil {
		t.Fatalf("RollbackFromChangeLog error: %v", err)
	}
	if len(prodRepo.updates) != 1 || prodRepo.updates[0]["is_active"] != false {
		t.Fatalf("expected product QuickUpdate is_active=false, got %+v", prodRepo.updates)
	}
	if mappingObj.IsActive {
		t.Fatal("expected mapping to be deactivated on new product rollback")
	}
	if logItem.SyncStatus != mappingdomain.UpstreamSyncStatusRolledBack || !logItem.IsRead {
		t.Fatalf("expected log rolled_back and read, got status=%s read=%v", logItem.SyncStatus, logItem.IsRead)
	}
}

type probeMissingAdapter struct {
	upstream.Adapter
	listResult *upstream.ProductListResult
	getErr     error
	probedIDs  []uint
}

func (a *probeMissingAdapter) ListCategories(_ context.Context) (*upstream.CategoryListResult, error) {
	return &upstream.CategoryListResult{Supported: false}, nil
}

func (a *probeMissingAdapter) ListProducts(_ context.Context, _ upstream.ListProductsOpts) (*upstream.ProductListResult, error) {
	return a.listResult, nil
}

func (a *probeMissingAdapter) GetProduct(_ context.Context, productID uint) (*upstream.UpstreamProduct, error) {
	a.probedIDs = append(a.probedIDs, productID)
	if productID == 100 {
		return &upstream.UpstreamProduct{ID: 100, IsActive: true, Title: jsonmap.JSON{"zh-CN": "在线商品"}}, nil
	}
	return nil, a.getErr
}

func TestSyncConnectionStockProbesMissingProductWhenIncludesInactiveFalse(t *testing.T) {
	conn := &siteconnectiondomain.Connection{
		ID:                 1,
		Name:               "滴滴批发",
		Protocol:           constants.ConnectionProtocolDidipifa,
		ExchangeRate:       decimal.NewFromInt(1),
		PriceMarkupPercent: decimal.Zero,
	}

	// Subcase A: 列表中消失且单品探活返回 ErrUpstreamProductUnavailable -> 本地自动下架并发送通知
	mapping100 := mappingdomain.Mapping{ID: 1, ConnectionID: 1, LocalProductID: 10, UpstreamProductID: 100, UpstreamStatus: mappingdomain.UpstreamStatusActive, IsActive: true}
	mapping200 := mappingdomain.Mapping{ID: 2, ConnectionID: 1, LocalProductID: 20, UpstreamProductID: 200, UpstreamStatus: mappingdomain.UpstreamStatusActive, IsActive: true}
	adapterA := &probeMissingAdapter{
		listResult: &upstream.ProductListResult{
			Total:            1,
			Page:             1,
			PageSize:         50,
			IncludesInactive: false,
			Items: []upstream.UpstreamProduct{
				{ID: 100, IsActive: true, Title: jsonmap.JSON{"zh-CN": "在线商品"}},
			},
		},
		getErr: upstream.ErrUpstreamProductUnavailable,
	}
	logRepoA := &stubChangeLogRepo{}
	notifierA := &stubChangeNotifier{}
	mapRepoA := &newProductFilterMappingRepo{mappedIDs: []uint{100, 200}}
	svcA := &Service{
		mappings:    mapRepoA,
		skuMappings: &recordingSKUMappingRepo{},
		products:    staticProductRepo{},
		skus:        &recordingSKURepo{},
		connections: staticConnectionProvider{conn: conn, adapter: adapterA},
		changeLogs:  logRepoA,
		notifier:    notifierA,
	}
	if err := svcA.SyncConnectionStock(1, []mappingdomain.Mapping{mapping100, mapping200}, 50, 10); err != nil {
		t.Fatalf("SyncConnectionStock subcase A failed: %v", err)
	}
	if len(adapterA.probedIDs) != 1 || adapterA.probedIDs[0] != 200 {
		t.Fatalf("expected missing product 200 probed, got %v", adapterA.probedIDs)
	}
	if len(logRepoA.created) != 1 || logRepoA.created[0].ChangeType != mappingdomain.UpstreamChangeTypeInactive {
		t.Fatalf("expected 1 inactive change log, got %+v", logRepoA.created)
	}
	if len(notifierA.sent) != 1 || notifierA.sent[0].ChangeType != mappingdomain.UpstreamChangeTypeInactive {
		t.Fatalf("expected 1 inactive notification, got %+v", notifierA.sent)
	}

	// Subcase B: 单品探活返回瞬时网络错误 -> 不误下架、不发通知
	adapterB := &probeMissingAdapter{
		listResult: adapterA.listResult,
		getErr:     errors.New("timeout"),
	}
	logRepoB := &stubChangeLogRepo{}
	notifierB := &stubChangeNotifier{}
	svcB := &Service{
		mappings:    &newProductFilterMappingRepo{mappedIDs: []uint{100, 200}},
		skuMappings: &recordingSKUMappingRepo{},
		products:    staticProductRepo{},
		skus:        &recordingSKURepo{},
		connections: staticConnectionProvider{conn: conn, adapter: adapterB},
		changeLogs:  logRepoB,
		notifier:    notifierB,
	}
	if err := svcB.SyncConnectionStock(1, []mappingdomain.Mapping{mapping100, mapping200}, 50, 10); err != nil {
		t.Fatalf("SyncConnectionStock subcase B failed: %v", err)
	}
	if len(logRepoB.created) != 0 || len(notifierB.sent) != 0 {
		t.Fatalf("expected no false unavailable logs/alerts on transient probe error, got logs=%d sent=%d", len(logRepoB.created), len(notifierB.sent))
	}
}

func TestDetectNewUpstreamProductsWithBaselineSkipsOldGoods(t *testing.T) {
	logRepo := &stubChangeLogRepo{}
	notifier := &stubChangeNotifier{}
	mapRepo := &newProductFilterMappingRepo{mappedIDs: []uint{10}}
	svc := &Service{
		mappings:   mapRepo,
		changeLogs: logRepo,
		notifier:   notifier,
	}
	upProducts := map[uint]upstream.UpstreamProduct{
		300: {ID: 300, Title: jsonmap.JSON{"zh-CN": "旧商品A"}, IsActive: true},
		500: {ID: 500, Title: jsonmap.JSON{"zh-CN": "基线商品B"}, IsActive: true},
		501: {ID: 501, Title: jsonmap.JSON{"zh-CN": "真正新品C"}, IsActive: true},
	}
	svc.detectNewUpstreamProductsWithBaseline(1, &siteconnectiondomain.Connection{ID: 1, Name: "滴滴批发"}, upProducts, nil, true, 500)

	if len(logRepo.created) != 1 || logRepo.created[0].UpstreamProductID != 501 {
		t.Fatalf("expected only product 501 above baseline 500, got %+v", logRepo.created)
	}
	if len(notifier.sent) != 1 || notifier.sent[0].UpstreamProductID != 501 {
		t.Fatalf("expected only 1 notification for 501, got %+v", notifier.sent)
	}
}

type autoSyncSKUMappingRepo struct {
	mappingcontract.SKUMappingRepository
	items []mappingdomain.SKUMapping
}

func (r *autoSyncSKUMappingRepo) ListByProductMapping(_ uint) ([]mappingdomain.SKUMapping, error) {
	out := make([]mappingdomain.SKUMapping, len(r.items))
	copy(out, r.items)
	return out, nil
}

func (r *autoSyncSKUMappingRepo) Update(item *mappingdomain.SKUMapping) error {
	for i := range r.items {
		if r.items[i].ID == item.ID {
			r.items[i] = *item
			return nil
		}
	}
	return nil
}

type autoSyncSKURepo struct {
	mappingcontract.SKURepository
	skus map[uint]*productdomain.ProductSKU
}

func (r *autoSyncSKURepo) GetByID(id uint) (*productdomain.ProductSKU, error) {
	if sku, ok := r.skus[id]; ok {
		copied := *sku
		return &copied, nil
	}
	return nil, errors.New("not found")
}

func (r *autoSyncSKURepo) ListByProduct(_ uint, _ bool) ([]productdomain.ProductSKU, error) {
	out := make([]productdomain.ProductSKU, 0, len(r.skus))
	for _, sku := range r.skus {
		out = append(out, *sku)
	}
	return out, nil
}

func (r *autoSyncSKURepo) Update(item *productdomain.ProductSKU) error {
	copied := *item
	r.skus[item.ID] = &copied
	return nil
}

type autoSyncProductRepo struct {
	mappingcontract.ProductRepository
	product *productdomain.Product
}

func (r *autoSyncProductRepo) GetByID(_ string) (*productdomain.Product, error) {
	copied := *r.product
	return &copied, nil
}

func (r *autoSyncProductRepo) Update(item *productdomain.Product) error {
	copied := *item
	r.product = &copied
	return nil
}

func TestSyncProductFromDataAutoApprovesSKUAndPriceChangesOnly(t *testing.T) {
	conn := &siteconnectiondomain.Connection{
		ID:                 1,
		Name:               "滴滴批发",
		ExchangeRate:       decimal.NewFromInt(1),
		PriceMarkupPercent: decimal.Zero,
		AutoSyncPrice:      true,
	}
	mapping := &mappingdomain.Mapping{
		ID:                      1,
		ConnectionID:            1,
		LocalProductID:          10,
		UpstreamProductID:       20,
		UpstreamStatus:          mappingdomain.UpstreamStatusActive,
		UpstreamFulfillmentType: constants.FulfillmentTypeManual,
		UpstreamTitleJSON:       jsonmap.JSON{"zh-CN": "旧标题"},
		IsActive:                true,
	}
	skuMapRepo := &autoSyncSKUMappingRepo{
		items: []mappingdomain.SKUMapping{
			{
				ID:               101,
				ProductMappingID: 1,
				LocalSKUID:       1001,
				UpstreamSKUID:    2001,
				UpstreamPrice:    money.FromDecimal(decimal.NewFromInt(10)),
				UpstreamIsActive: true,
			},
		},
	}
	skuRepo := &autoSyncSKURepo{
		skus: map[uint]*productdomain.ProductSKU{
			1001: {
				ID:             1001,
				ProductID:      10,
				SKUCode:        "SKU-1001",
				PriceAmount:    money.FromDecimal(decimal.NewFromInt(10)),
				SpecValuesJSON: jsonmap.JSON{"zh-CN": "月卡"},
				IsActive:       true,
			},
		},
	}
	prodRepo := &autoSyncProductRepo{
		product: &productdomain.Product{
			ID:              10,
			TitleJSON:       jsonmap.JSON{"zh-CN": "旧标题"},
			PriceAmount:     money.FromDecimal(decimal.NewFromInt(10)),
			FulfillmentType: constants.FulfillmentTypeUpstream,
			IsActive:        true,
		},
	}
	mapRepo := &recordingMappingRepo{mapping: mapping}
	logRepo := &stubChangeLogRepo{}
	svc := &Service{
		mappings:    mapRepo,
		skuMappings: skuMapRepo,
		products:    prodRepo,
		skus:        skuRepo,
		changeLogs:  logRepo,
	}

	// 场景 A：仅上游 SKU 价格变更，自动放行，不进入 pending_apply
	upPriceOnly := &upstream.UpstreamProduct{
		ID:              20,
		Title:           jsonmap.JSON{"zh-CN": "旧标题"},
		FulfillmentType: constants.FulfillmentTypeManual,
		IsActive:        true,
		SKUs: []upstream.UpstreamSKU{
			{
				ID:          2001,
				PriceAmount: "25.00",
				StockStatus: constants.ProductStockStatusInStock,
				IsActive:    true,
				SpecValues:  jsonmap.JSON{"zh-CN": "月卡"},
			},
		},
	}
	svc.syncProductFromData(mapping, conn, upPriceOnly, nil, nil, true, nil)
	if !skuRepo.skus[1001].PriceAmount.Decimal.Equal(decimal.NewFromInt(25)) {
		t.Fatalf("expected SKU price auto-updated to 25, got %s", skuRepo.skus[1001].PriceAmount.Decimal.String())
	}
	if len(logRepo.created) != 1 {
		t.Fatalf("expected 1 change log for price change, got %d: %+v", len(logRepo.created), logRepo.created)
	}
	if logRepo.created[0].SyncStatus != mappingdomain.UpstreamSyncStatusSynced {
		t.Fatalf("expected synced log for sku_price, got status=%s", logRepo.created[0].SyncStatus)
	}

	// 场景 B：上游标题变更也自动放行，更新上游渠道标题快照但不覆盖本地商品名称
	logRepo.created = nil
	upTitleChanged := &upstream.UpstreamProduct{
		ID:              20,
		Title:           jsonmap.JSON{"zh-CN": "新标题"},
		FulfillmentType: constants.FulfillmentTypeManual,
		IsActive:        true,
		SKUs: []upstream.UpstreamSKU{
			{
				ID:          2001,
				PriceAmount: "25.00",
				StockStatus: constants.ProductStockStatusInStock,
				IsActive:    true,
				SpecValues:  jsonmap.JSON{"zh-CN": "月卡"},
			},
		},
	}
	svc.syncProductFromData(mapping, conn, upTitleChanged, nil, nil, true, nil)
	if len(logRepo.created) != 1 {
		t.Fatalf("expected 1 change log for title change, got %d", len(logRepo.created))
	}
	if logRepo.created[0].SyncStatus != mappingdomain.UpstreamSyncStatusSynced {
		t.Fatalf("expected synced log for title change, got status=%s", logRepo.created[0].SyncStatus)
	}
	if mapRepo.mapping.UpstreamTitleJSON["zh-CN"] != "新标题" {
		t.Fatalf("expected mapping UpstreamTitleJSON updated to 新标题, got %v", mapRepo.mapping.UpstreamTitleJSON["zh-CN"])
	}
	if prodRepo.product.TitleJSON["zh-CN"] != "旧标题" {
		t.Fatalf("expected local product TitleJSON preserved as 旧标题, got %v", prodRepo.product.TitleJSON["zh-CN"])
	}
}

func TestDetectNewUpstreamProductsWithKnownSetCatchesLowerIDNewProduct(t *testing.T) {
	logRepo := &stubChangeLogRepo{}
	notifier := &stubChangeNotifier{}
	mapRepo := &newProductFilterMappingRepo{mappedIDs: []uint{10}}
	svc := &Service{
		mappings:   mapRepo,
		changeLogs: logRepo,
		notifier:   notifier,
	}
	upProducts := map[uint]upstream.UpstreamProduct{
		622: {ID: 622, Title: jsonmap.JSON{"zh-CN": "Google 7天+"}, IsActive: true},
		625: {ID: 625, Title: jsonmap.JSON{"zh-CN": "已有商品"}, IsActive: true},
	}
	knownSet := map[uint]struct{}{625: {}}
	svc.detectNewUpstreamProductsWithKnownSet(3, &siteconnectiondomain.Connection{ID: 3, Name: "didipifa"}, upProducts, nil, true, 625, knownSet)

	if len(logRepo.created) != 1 || logRepo.created[0].UpstreamProductID != 622 {
		t.Fatalf("expected product 622 not in knownSet to be detected even with ID <= 625, got %+v", logRepo.created)
	}
	if len(notifier.sent) != 1 || notifier.sent[0].UpstreamProductID != 622 {
		t.Fatalf("expected 1 notification for 622, got %+v", notifier.sent)
	}
}

func TestBatchChangeNotifierMergesSameConnectionAndType(t *testing.T) {
	inner := &stubChangeNotifier{}
	batch := newBatchChangeNotifier(inner)

	_ = batch.NotifyUpstreamProductChange(mappingcontract.UpstreamChangeNotification{
		MappingID:         11,
		ConnectionName:    "5ee.ee",
		CategoryName:      "Telegram新号",
		LocalProductID:    101,
		UpstreamProductID: 201,
		ProductTitle:      "商品A",
		ChangeType:        mappingdomain.UpstreamChangeTypePrice,
		ChangeTypeLabel:   "价格变更",
		ChangesSummary:    "- SKU 月卡：上游 10.00 -> 12.00",
	})
	_ = batch.NotifyUpstreamProductChange(mappingcontract.UpstreamChangeNotification{
		MappingID:         12,
		ConnectionName:    "5ee.ee",
		CategoryName:      "Telegram月号",
		LocalProductID:    102,
		UpstreamProductID: 202,
		ProductTitle:      "商品B",
		ChangeType:        mappingdomain.UpstreamChangeTypePrice,
		ChangeTypeLabel:   "价格变更",
		ChangesSummary:    "- SKU 月卡：上游 20.00 -> 25.00",
	})
	_ = batch.NotifyUpstreamProductChange(mappingcontract.UpstreamChangeNotification{
		MappingID:         13,
		ConnectionName:    "5ee.ee",
		CategoryName:      "Telegram新号",
		LocalProductID:    103,
		UpstreamProductID: 203,
		ProductTitle:      "商品C",
		ChangeType:        mappingdomain.UpstreamChangeTypeInactive,
		ChangeTypeLabel:   "上游下架",
		ChangesSummary:    "- 商品状态：在售 -> 上游已下架",
	})

	batch.Flush()

	if len(inner.sent) != 2 {
		t.Fatalf("expected 2 merged notifications (1 price batch + 1 single inactive), got %d", len(inner.sent))
	}
	if inner.sent[0].ChangeType != mappingdomain.UpstreamChangeTypePrice {
		t.Fatalf("expected first batch to be price_changed, got %s", inner.sent[0].ChangeType)
	}
	if inner.sent[0].CategoryName != "Telegram新号、Telegram月号" {
		t.Fatalf("expected merged categories, got %q", inner.sent[0].CategoryName)
	}
	if inner.sent[1].ProductTitle != "商品C" {
		t.Fatalf("expected single item preserved as 商品C, got %q", inner.sent[1].ProductTitle)
	}
}

func TestSyncProductAutoReactivatesLocalProductAndNotifies(t *testing.T) {
	conn := &siteconnectiondomain.Connection{
		ID:                 3,
		Name:               "didipifa",
		ExchangeRate:       decimal.NewFromInt(1),
		PriceMarkupPercent: decimal.Zero,
		AutoSyncPrice:      true,
	}
	mapping := &mappingdomain.Mapping{
		ID:                      801,
		ConnectionID:            3,
		LocalProductID:          757,
		UpstreamProductID:       278,
		UpstreamStatus:          mappingdomain.UpstreamStatusInactive,
		UpstreamFulfillmentType: constants.FulfillmentTypeAuto,
		UpstreamTitleJSON:       jsonmap.JSON{"zh-CN": "美国TG一年会员"},
		IsActive:                true,
	}
	skuMapRepo := &autoSyncSKUMappingRepo{
		items: []mappingdomain.SKUMapping{
			{
				ID:               901,
				ProductMappingID: 801,
				LocalSKUID:       9001,
				UpstreamSKUID:    278,
				UpstreamPrice:    money.FromDecimal(decimal.NewFromInt(32)),
				UpstreamIsActive: false,
			},
		},
	}
	skuRepo := &autoSyncSKURepo{
		skus: map[uint]*productdomain.ProductSKU{
			9001: {
				ID:             9001,
				ProductID:      757,
				SKUCode:        "DEFAULT",
				PriceAmount:    money.FromDecimal(decimal.NewFromInt(32)),
				SpecValuesJSON: jsonmap.JSON{},
				IsActive:       false,
			},
		},
	}
	prodRepo := &autoSyncProductRepo{
		product: &productdomain.Product{
			ID:              757,
			TitleJSON:       jsonmap.JSON{"zh-CN": "+1 美国 Telegram账号"},
			PriceAmount:     money.FromDecimal(decimal.NewFromInt(32)),
			FulfillmentType: constants.FulfillmentTypeUpstream,
			IsActive:        false,
		},
	}
	mapRepo := &recordingMappingRepo{mapping: mapping}
	logRepo := &stubChangeLogRepo{}
	notifier := &stubChangeNotifier{}
	svc := &Service{
		mappings:    mapRepo,
		skuMappings: skuMapRepo,
		products:    prodRepo,
		skus:        skuRepo,
		changeLogs:  logRepo,
		notifier:    notifier,
	}

	upProduct := &upstream.UpstreamProduct{
		ID:              278,
		Title:           jsonmap.JSON{"zh-CN": "美国TG一年会员"},
		FulfillmentType: constants.FulfillmentTypeAuto,
		IsActive:        true,
		SKUs: []upstream.UpstreamSKU{
			{
				ID:          278,
				SKUCode:     "DEFAULT",
				PriceAmount: "32.00",
				StockStatus: constants.ProductStockStatusInStock,
				IsActive:    true,
			},
		},
	}
	now := time.Now()
	svc.syncProductFromDataWithNotifier(mapping, conn, upProduct, &now, nil, true, nil, notifier)

	if mapRepo.mapping.UpstreamStatus != mappingdomain.UpstreamStatusActive {
		t.Fatalf("expected mapping UpstreamStatus=active, got %s", mapRepo.mapping.UpstreamStatus)
	}
	if !prodRepo.product.IsActive {
		t.Fatal("expected local product auto-reactivated (IsActive=true)")
	}
	var reactivateLog *mappingdomain.UpstreamChangeLog
	for i := range logRepo.created {
		if logRepo.created[i].ChangeType == mappingdomain.UpstreamChangeTypeReactivated {
			reactivateLog = logRepo.created[i]
			break
		}
	}
	if reactivateLog == nil {
		t.Fatalf("expected reactivated change log, got %+v", logRepo.created)
	}
	if !strings.Contains(reactivateLog.Summary, "本地已自动重新上架") {
		t.Fatalf("expected summary to mention auto-reactivation, got %q", reactivateLog.Summary)
	}
	var reactivateNotif *mappingcontract.UpstreamChangeNotification
	for i := range notifier.sent {
		if notifier.sent[i].ChangeType == mappingdomain.UpstreamChangeTypeReactivated {
			reactivateNotif = &notifier.sent[i]
			break
		}
	}
	if reactivateNotif == nil {
		t.Fatalf("expected reactivated notification sent, got %+v", notifier.sent)
	}
}

func TestSyncProductAppliesPriceMarkupTiersOnPriceChange(t *testing.T) {
	conn := &siteconnectiondomain.Connection{
		ID:                 3,
		Name:               "didipifa",
		ExchangeRate:       decimal.NewFromInt(1),
		PriceMarkupPercent: decimal.NewFromInt(150),
		PriceRoundingMode:  "none",
		PriceMarkupTiers:   didipifaSampleTiers(),
		AutoSyncPrice:      true,
	}
	mapping := &mappingdomain.Mapping{
		ID:                      802,
		ConnectionID:            3,
		LocalProductID:          758,
		UpstreamProductID:       279,
		UpstreamStatus:          mappingdomain.UpstreamStatusActive,
		UpstreamFulfillmentType: constants.FulfillmentTypeAuto,
		UpstreamTitleJSON:       jsonmap.JSON{"zh-CN": "美国TG"},
		IsActive:                true,
	}
	skuMapRepo := &autoSyncSKUMappingRepo{
		items: []mappingdomain.SKUMapping{
			{
				ID:               902,
				ProductMappingID: 802,
				LocalSKUID:       9002,
				UpstreamSKUID:    279,
				UpstreamPrice:    money.FromDecimal(decimal.RequireFromString("1.50")),
				UpstreamIsActive: true,
			},
		},
	}
	skuRepo := &autoSyncSKURepo{
		skus: map[uint]*productdomain.ProductSKU{
			9002: {
				ID:          9002,
				ProductID:   758,
				SKUCode:     "DEFAULT",
				PriceAmount: money.FromDecimal(decimal.NewFromInt(4)),
				IsActive:    true,
			},
		},
	}
	prodRepo := &autoSyncProductRepo{
		product: &productdomain.Product{
			ID:              758,
			TitleJSON:       jsonmap.JSON{"zh-CN": "美国TG"},
			PriceAmount:     money.FromDecimal(decimal.NewFromInt(4)),
			FulfillmentType: constants.FulfillmentTypeUpstream,
			IsActive:        true,
		},
	}
	svc := &Service{
		mappings:    &recordingMappingRepo{mapping: mapping},
		skuMappings: skuMapRepo,
		products:    prodRepo,
		skus:        skuRepo,
		changeLogs:  &stubChangeLogRepo{},
		notifier:    &stubChangeNotifier{},
	}

	// 上游从 1.50 涨价到 32.00：自动命中 [20, 50) 档位 (+25% + ceil_int) -> 40.00
	upProduct := &upstream.UpstreamProduct{
		ID:              279,
		Title:           jsonmap.JSON{"zh-CN": "美国TG"},
		FulfillmentType: constants.FulfillmentTypeAuto,
		IsActive:        true,
		SKUs: []upstream.UpstreamSKU{
			{
				ID:          279,
				SKUCode:     "DEFAULT",
				PriceAmount: "32.00",
				StockStatus: constants.ProductStockStatusInStock,
				IsActive:    true,
			},
		},
	}
	now := time.Now()
	svc.syncProductFromDataWithNotifier(mapping, conn, upProduct, &now, nil, true, nil, nil)

	if got := skuRepo.skus[9002].PriceAmount.String(); got != "40.00" {
		t.Fatalf("synced SKU price = %s, want 40.00", got)
	}
	if got := prodRepo.product.PriceAmount.String(); got != "40.00" {
		t.Fatalf("synced product price = %s, want 40.00", got)
	}
}
