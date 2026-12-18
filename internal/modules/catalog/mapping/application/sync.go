package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	mappingcontract "github.com/dujiao-next/internal/modules/catalog/mapping/contract"
	mappingdomain "github.com/dujiao-next/internal/modules/catalog/mapping/domain"
	siteconnectioncontract "github.com/dujiao-next/internal/modules/siteconnection/contract"

	siteconnectiondomain "github.com/dujiao-next/internal/modules/siteconnection/domain"

	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"

	"github.com/dujiao-next/internal/cache"
	"github.com/dujiao-next/internal/constants"
	"github.com/dujiao-next/internal/logger"
	settingsintegration "github.com/dujiao-next/internal/modules/settings/schema/integration"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/dujiao-next/internal/upstream"

	"github.com/shopspring/decimal"
)

// SyncProduct 同步单个映射商品的上游数据（全量同步）
func (s *Service) SyncProduct(mappingID uint) error {
	mapping, err := s.mappings.GetByID(mappingID)
	if err != nil {
		return err
	}
	if mapping == nil {
		return mappingcontract.ErrMappingNotFound
	}

	conn, err := s.connections.GetByID(mapping.ConnectionID)
	if err != nil {
		return err
	}
	if conn == nil {
		return siteconnectioncontract.ErrNotFound
	}

	adapter, err := s.connections.GetAdapter(conn)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	upProduct, err := adapter.GetProduct(ctx, mapping.UpstreamProductID)
	if err != nil {
		// 上游软删除 → 标记本地为 deleted，自动停用映射
		if errors.Is(err, upstream.ErrUpstreamProductDeleted) {
			now := time.Now()
			return s.markUpstreamUnavailable(mapping, mappingdomain.UpstreamStatusDeleted, now)
		}
		// 旧版上游下架兜底（新版上游下架返回 200 + is_active=false，走下方分支）
		if errors.Is(err, upstream.ErrUpstreamProductUnavailable) {
			now := time.Now()
			return s.markUpstreamUnavailable(mapping, mappingdomain.UpstreamStatusInactive, now)
		}
		return fmt.Errorf("fetch upstream product: %w", err)
	}

	now := time.Now()

	// 上游 200 但 is_active=false → 视为下架。
	// 放在拉分类树之前：分类接口出问题时，上游下架的商品在本地仍然要能正常停用。
	if !upProduct.IsActive {
		return s.markUpstreamUnavailable(mapping, mappingdomain.UpstreamStatusInactive, now)
	}

	// 记录上游分类并按分类解析加价（分类自身 → 父分类 → 连接默认）。
	mapping.UpstreamCategoryID = upProduct.CategoryID

	// 先算出这一轮是否真的要用加价改价，再决定要不要拉分类树。
	// SyncProduct 也会被下单前的实时库存检查调用，无条件拉分类树会让每次检查都多一次上游请求。
	skuMappings, err := s.skuMappings.ListByProductMapping(mappingID)
	if err != nil {
		return err
	}
	existingUpstreamSKU := make(map[uint]struct{}, len(skuMappings))
	for _, sm := range skuMappings {
		existingUpstreamSKU[sm.UpstreamSKUID] = struct{}{}
	}
	hasNewSKU := false
	for _, upSKU := range upProduct.SKUs {
		if _, ok := existingUpstreamSKU[upSKU.ID]; !ok {
			hasNewSKU = true
			break
		}
	}
	needsPricing := conn.AutoSyncPrice || hasNewSKU || len(upProduct.WholesalePrices) > 0

	var categoryParents map[uint]uint
	// 分类树是否可用：false 表示这一轮不能安全算价，下游只同步库存/上下架，不改售价。
	markupReady := true
	if needsPricing && categoryMarkupsNeedParents(conn.CategoryMarkups, upProduct.CategoryID) {
		parents, parentsOK := s.upstreamCategoryParents(ctx, adapter, conn)
		if !parentsOK {
			// 配置了分类加价却拿不到分类树：不能按默认加价把价格改低。
			// 与 SyncConnectionStock / syncProductFromData 保持一致：不返回错误，
			// 库存与上下架照常同步，只跳过改价，下一轮同步再补。
			markupReady = false
			logger.Warnw("sync_skip_price_recalc_category_tree_unavailable",
				"mapping_id", mapping.ID, "upstream_category_id", upProduct.CategoryID)
		} else {
			categoryParents = parents
		}
	}

	// ── 1. 同步本地商品字段（表单配置、上下架状态） ──
	localProduct, err := s.products.GetByID(strconv.FormatUint(uint64(mapping.LocalProductID), 10))
	if err != nil {
		return fmt.Errorf("get local product: %w", err)
	}
	changes := collectUpstreamProductBaseChanges(mapping, localProduct, upProduct)
	if localProduct != nil {
		needsProductUpdate := false
		// 同步人工交付表单配置
		if upProduct.ManualFormSchema != nil {
			localProduct.ManualFormSchemaJSON = upProduct.ManualFormSchema
			needsProductUpdate = true
		}
		if needsProductUpdate {
			_ = s.products.Update(localProduct)
		}
	}

	// ── 2. 同步 SKU：新增 / 更新 / 停用 ──
	// skuMappings 已在上面判断是否需要算价时读取过。

	// 构建上游 SKU 查找表
	upstreamSKUMap := make(map[uint]upstream.UpstreamSKU, len(upProduct.SKUs))
	for _, us := range upProduct.SKUs {
		upstreamSKUMap[us.ID] = us
	}

	// 构建已有映射查找表（按上游 SKU ID）
	existingByUpstreamID := make(map[uint]*mappingdomain.SKUMapping, len(skuMappings))
	for i := range skuMappings {
		existingByUpstreamID[skuMappings[i].UpstreamSKUID] = &skuMappings[i]
	}

	// 2a. 更新已有映射 + 同步本地 SKU
	for i := range skuMappings {
		upSKU, ok := upstreamSKUMap[skuMappings[i].UpstreamSKUID]
		if !ok {
			if skuMappings[i].UpstreamIsActive {
				changes = append(changes, mappingdomain.UpstreamChangeDetail{
					Field:  "sku_removed",
					Label:  fmt.Sprintf("SKU #%d", skuMappings[i].UpstreamSKUID),
					Before: "上架",
					After:  "上游已删除（本地已停用）",
				})
			}
			// 上游 SKU 已删除 → 停用本地 SKU 和映射
			skuMappings[i].UpstreamIsActive = false
			skuMappings[i].UpstreamStock = 0
			skuMappings[i].StockSyncedAt = &now
			_ = s.skuMappings.Update(&skuMappings[i])

			// 停用本地 SKU
			localSKU, _ := s.skus.GetByID(skuMappings[i].LocalSKUID)
			if localSKU != nil && localSKU.IsActive {
				localSKU.IsActive = false
				_ = s.skus.Update(localSKU)
			}
			continue
		}

		upPrice, _ := decimal.NewFromString(upSKU.PriceAmount)
		localSKU, _ := s.skus.GetByID(skuMappings[i].LocalSKUID)
		var newLocalPrice *decimal.Decimal
		if conn.AutoSyncPrice && markupReady {
			val := CalculateLocalPriceForConnection(conn, upPrice, upProduct.CategoryID, categoryParents)
			newLocalPrice = &val
		}
		changes = append(changes, collectUpstreamSKUChanges(&skuMappings[i], localSKU, upSKU, upPrice, newLocalPrice)...)

		// 更新 SKU 映射记录
		skuMappings[i].UpstreamPrice = money.FromDecimal(upPrice.Round(2))
		skuMappings[i].UpstreamIsActive = upSKU.IsActive
		skuMappings[i].StockSyncedAt = &now
		skuMappings[i].UpstreamStock = upSKU.StockQuantity
		_ = s.skuMappings.Update(&skuMappings[i])

		// 同步本地 SKU 字段
		if localSKU != nil {
			localSKU.SpecValuesJSON = upSKU.SpecValues
			localSKU.IsActive = upSKU.IsActive
			// 如果启用了自动同步价格，按加价比例更新本地售价和成本价。
			// 分类树拿不到时跳过改价，避免按默认加价把售价改低。
			if newLocalPrice != nil {
				localSKU.PriceAmount = money.FromDecimal(newLocalPrice.Round(2))
				localSKU.CostPriceAmount = money.FromDecimal(convertCurrency(upPrice, conn.ExchangeRate).Round(2))
			}
			_ = s.skus.Update(localSKU)
		}
	}

	// 2b. 上游新增的 SKU → 创建本地 SKU + 映射
	// 分类树拿不到时不建：按错误的加价建出来就是一个已上架的错价 SKU，比晚一轮更糟。
	for _, upSKU := range upProduct.SKUs {
		if _, exists := existingByUpstreamID[upSKU.ID]; exists {
			continue
		}
		if !markupReady {
			continue
		}

		skuPrice, _ := decimal.NewFromString(upSKU.PriceAmount)
		localPrice := CalculateLocalPriceForConnection(conn, skuPrice, upProduct.CategoryID, categoryParents)
		newLocalSKU := productdomain.ProductSKU{
			ProductID:       mapping.LocalProductID,
			SKUCode:         upSKU.SKUCode,
			SpecValuesJSON:  upSKU.SpecValues,
			PriceAmount:     money.FromDecimal(localPrice.Round(2)),
			CostPriceAmount: money.FromDecimal(convertCurrency(skuPrice, conn.ExchangeRate).Round(2)), // 成本价 = 上游价格 × 汇率（本地币种）
			IsActive:        upSKU.IsActive,
			SortOrder:       0,
		}
		if err := s.skus.Create(&newLocalSKU); err != nil {
			continue
		}
		changes = append(changes, mappingdomain.UpstreamChangeDetail{
			Field:  "sku_added",
			Label:  fmt.Sprintf("新增 SKU %s", formatUpstreamSKULabel(upSKU)),
			Before: "无",
			After:  fmt.Sprintf("上游价 %s / 本地价 %s", skuPrice.Round(2).StringFixed(2), localPrice.Round(2).StringFixed(2)),
		})

		newMapping := &mappingdomain.SKUMapping{
			ProductMappingID: mappingID,
			LocalSKUID:       newLocalSKU.ID,
			UpstreamSKUID:    upSKU.ID,
			UpstreamPrice:    money.FromDecimal(skuPrice.Round(2)),
			UpstreamIsActive: upSKU.IsActive,
			UpstreamStock:    upSKU.StockQuantity,
			StockSyncedAt:    &now,
		}
		_ = s.skuMappings.Create(newMapping)
	}

	// ── 2c. 如果启用了自动同步价格，更新 Product.PriceAmount 为最低 SKU 价格 ──
	if conn.AutoSyncPrice && markupReady && localProduct != nil {
		s.recalcProductPrice(localProduct)
	}

	// 上游未返回批发价时不覆盖本地配置，避免运营手动配置被同步任务清空。
	if markupReady && len(upProduct.WholesalePrices) > 0 && localProduct != nil {
		if err := s.syncUpstreamWholesalePrices(mapping, localProduct.ID, conn, upProduct, categoryParents); err != nil {
			logger.Warnw("sync_upstream_wholesale_prices_failed",
				"mapping_id", mapping.ID,
				"connection_id", mapping.ConnectionID,
				"upstream_product_id", mapping.UpstreamProductID,
				"local_product_id", mapping.LocalProductID,
				"error", err,
			)
		}
	}

	// ── 3. 更新同步时间 + 上游交付类型 + 状态恢复 ──
	upFulfillment := upProduct.FulfillmentType
	if upFulfillment != constants.FulfillmentTypeAuto {
		upFulfillment = constants.FulfillmentTypeManual
	}
	mapping.UpstreamFulfillmentType = upFulfillment
	if upProduct.CategoryID > 0 {
		mapping.UpstreamCategoryID = upProduct.CategoryID
	}
	if titleSnapshot := cloneJSONMap(upProduct.Title); len(titleSnapshot) > 0 {
		mapping.UpstreamTitleJSON = titleSnapshot
	}
	if descSnapshot := cloneJSONMap(upProduct.Description); len(descSnapshot) > 0 {
		mapping.UpstreamDescriptionJSON = descSnapshot
	}
	if contentSnapshot := cloneJSONMap(upProduct.Content); len(contentSnapshot) > 0 {
		mapping.UpstreamContentJSON = contentSnapshot
	}
	mapping.UpstreamStatus = mappingdomain.UpstreamStatusActive
	mapping.LastSyncedAt = &now
	if err := s.mappings.Update(mapping); err != nil {
		return err
	}
	s.recordUpstreamChanges(mapping, conn, localProduct, upProduct, changes, conn.AutoSyncPrice && markupReady, false)
	return nil
}

func (s *Service) syncUpstreamWholesalePrices(mapping *mappingdomain.Mapping, localProductID uint, conn *siteconnectiondomain.Connection, upProduct *upstream.UpstreamProduct, categoryParents map[uint]uint) error {
	if s == nil || mapping == nil || conn == nil || upProduct == nil || localProductID == 0 || len(upProduct.WholesalePrices) == 0 {
		return nil
	}
	localSKUs, err := s.skus.ListByProduct(localProductID, false)
	if err != nil {
		return err
	}
	skuMappings, err := s.skuMappings.ListByProductMapping(mapping.ID)
	if err != nil {
		return err
	}
	wholesalePrices := convertUpstreamWholesalePricesForConnection(
		upProduct.WholesalePrices,
		conn,
		upProduct.CategoryID,
		categoryParents,
		buildUpstreamWholesaleSKUIndex(localSKUs, upProduct.SKUs, skuMappings),
	)
	if len(wholesalePrices) == 0 {
		logger.Warnw("sync_upstream_wholesale_prices_empty_after_convert",
			"mapping_id", mapping.ID,
			"connection_id", mapping.ConnectionID,
			"upstream_product_id", mapping.UpstreamProductID,
			"local_product_id", localProductID,
			"upstream_tier_count", len(upProduct.WholesalePrices),
		)
		return nil
	}
	return s.products.QuickUpdate(
		strconv.FormatUint(uint64(localProductID), 10),
		map[string]interface{}{"wholesale_prices": wholesalePrices},
	)
}

// markUpstreamUnavailable 上游下架/删除时的统一处理
// status: mappingdomain.UpstreamStatusInactive(下架) / mappingdomain.UpstreamStatusDeleted(已删除)
//   - 本地 Product 下架（IsActive=false），不删除
//   - 所有 SKUMapping 标记为 UpstreamIsActive=false, UpstreamStock=0
//   - 所有本地 SKU 下架
//   - mapping.UpstreamStatus 写入对应状态
//   - status==deleted 时同时停用映射（IsActive=false），避免后续白白调上游
func (s *Service) markUpstreamUnavailable(mapping *mappingdomain.Mapping, status string, now time.Time) error {
	return s.markUpstreamUnavailableWithCategories(mapping, status, now, nil)
}

func (s *Service) markUpstreamUnavailableWithCategories(mapping *mappingdomain.Mapping, status string, now time.Time, catMap map[uint]upstream.UpstreamCategory) error {
	return s.markUpstreamUnavailableWithNotifier(mapping, status, now, catMap, s.notifier)
}

func (s *Service) markUpstreamUnavailableWithNotifier(mapping *mappingdomain.Mapping, status string, now time.Time, catMap map[uint]upstream.UpstreamCategory, notifier mappingcontract.ChangeNotifier) error {
	previousStatus := mapping.UpstreamStatus

	// 本地商品下架
	localProduct, err := s.products.GetByID(strconv.FormatUint(uint64(mapping.LocalProductID), 10))
	if err == nil && localProduct != nil && localProduct.IsActive {
		localProduct.IsActive = false
		_ = s.products.Update(localProduct)
	}

	// SKU 映射 + 本地 SKU 下架
	skuMappings, _ := s.skuMappings.ListByProductMapping(mapping.ID)
	for i := range skuMappings {
		skuMappings[i].UpstreamIsActive = false
		skuMappings[i].UpstreamStock = 0
		skuMappings[i].StockSyncedAt = &now
		_ = s.skuMappings.Update(&skuMappings[i])

		localSKU, _ := s.skus.GetByID(skuMappings[i].LocalSKUID)
		if localSKU != nil && localSKU.IsActive {
			localSKU.IsActive = false
			_ = s.skus.Update(localSKU)
		}
	}

	mapping.UpstreamStatus = status
	mapping.LastSyncedAt = &now
	if status == mappingdomain.UpstreamStatusDeleted {
		mapping.IsActive = false
	}
	if err := s.mappings.Update(mapping); err != nil {
		return err
	}

	if previousStatus != status {
		afterText := "上游已下架（本地已自动下架）"
		if status == mappingdomain.UpstreamStatusDeleted {
			afterText = "上游已删除（本地已自动下架并停用映射）"
		}
		var conn *siteconnectiondomain.Connection
		if mapping.Connection != nil {
			conn = mapping.Connection
		} else if s.connections != nil && mapping.ConnectionID > 0 {
			conn, _ = s.connections.GetByID(mapping.ConnectionID)
		}
		s.recordUpstreamChangesWithNotifier(mapping, conn, localProduct, nil, []mappingdomain.UpstreamChangeDetail{
			{
				Field:  "status",
				Label:  "商品状态",
				Before: upstreamStatusText(previousStatus),
				After:  afterText,
			},
		}, false, false, catMap, notifier)
	}

	logger.Infow("upstream_product_unavailable",
		"mapping_id", mapping.ID,
		"connection_id", mapping.ConnectionID,
		"upstream_product_id", mapping.UpstreamProductID,
		"local_product_id", mapping.LocalProductID,
		"status", status,
	)
	return nil
}

// SyncAllStock 同步所有活跃映射的库存（供定时任务调用）
// 使用 Redis 锁防止任务重叠执行，并发调用上游 API 提升吞吐量
func (s *Service) SyncAllStock(cfg settingsintegration.UpstreamSyncConfig) error {
	ctx := context.Background()
	const lockKey = "upstream:sync_stock_running"

	locked, err := cache.SetNX(ctx, lockKey, "1", 30*time.Minute)
	if err != nil {
		logger.Warnw("sync_stock_lock_error", "error", err)
		// Redis 不可用时降级为直接执行
	} else if !locked {
		logger.Debugw("sync_stock_skip_already_running")
		return nil
	}
	defer cache.Del(ctx, lockKey)

	mappings, err := s.mappings.ListAllActive()
	if err != nil {
		return err
	}

	// ── 按连接分组 ──
	byConn := make(map[uint][]mappingdomain.Mapping)
	for _, m := range mappings {
		byConn[m.ConnectionID] = append(byConn[m.ConnectionID], m)
	}
	if lister, ok := s.connections.(interface {
		ListActive() ([]siteconnectiondomain.Connection, error)
	}); ok {
		if activeConns, listErr := lister.ListActive(); listErr == nil {
			for _, c := range activeConns {
				if strings.EqualFold(strings.TrimSpace(c.MonitorReceiveMode), "none") {
					continue
				}
				if _, exists := byConn[c.ID]; !exists {
					byConn[c.ID] = nil
				}
			}
		}
	}
	if len(byConn) == 0 {
		return nil
	}

	var mu sync.Mutex
	var errs []error
	var wg sync.WaitGroup

	// 每个连接并发处理，并发数由配置控制
	sem := make(chan struct{}, cfg.SyncConnConcurrency)

	for connID, connMappings := range byConn {
		wg.Add(1)
		sem <- struct{}{}
		go func(connID uint, connMappings []mappingdomain.Mapping) {
			defer wg.Done()
			defer func() { <-sem }()
			if err := s.SyncConnectionStock(connID, connMappings, cfg.SyncPageSize, cfg.SyncMaxPages); err != nil {
				mu.Lock()
				errs = append(errs, err)
				mu.Unlock()
				logger.Warnw("sync_connection_stock_failed", "connection_id", connID, "error", err)
			}
		}(connID, connMappings)
	}
	wg.Wait()
	return errors.Join(errs...)
}

// EnsureUpstreamStockForOrder 下单前对上游履约 SKU 进行库存兜底校验。
//
// 语义（失败优先安全开放，避免上游抖动导致全站不能下单）：
//   - 该 SKU 没有上游映射 → 视为非上游商品，返回 nil（不做任何事）
//   - 本地缓存 upstream_stock == -1 → 上游无限库存，返回 nil
//   - 本地缓存 upstream_stock >= requiredQty → 缓存充足，返回 nil
//   - 否则触发实时同步上游单品，再读缓存：
//     · 同步失败 → 返回 nil（容忍上游抖动，让缓存继续兜底）
//     · 同步后仍 < requiredQty → 返回 mappingcontract.ErrUpstreamStockInsufficient
//
// 后台 "pre_order_stock_check_enabled" 关闭时整个方法直接返回 nil。
func (s *Service) EnsureUpstreamStockForOrder(localSKUID uint, requiredQty int) error {
	if s == nil || s.skuMappings == nil || localSKUID == 0 || requiredQty <= 0 {
		return nil
	}

	// 后台总开关
	if s.settings != nil {
		cfg, err := s.settings.GetUpstreamSyncConfig("")
		if err == nil && !cfg.PreOrderStockCheckEnabled {
			return nil
		}
	}

	skuMapping, err := s.skuMappings.GetByLocalSKUID(localSKUID)
	if err != nil {
		// 查库失败不阻断下单
		logger.Warnw("preorder_stock_check_sku_mapping_lookup_failed", "local_sku_id", localSKUID, "error", err)
		return nil
	}
	if skuMapping == nil {
		// 没有上游映射 = 非上游商品
		return nil
	}
	if skuMapping.UpstreamStock < 0 {
		// 无限库存
		return nil
	}
	if skuMapping.UpstreamStock >= requiredQty {
		return nil
	}

	// 缓存库存不足 → 实时同步上游商品
	if syncErr := s.SyncProduct(skuMapping.ProductMappingID); syncErr != nil {
		// 上游抖动：fail-open，记录但不阻断下单
		logger.Warnw("preorder_stock_check_realtime_sync_failed",
			"local_sku_id", localSKUID,
			"product_mapping_id", skuMapping.ProductMappingID,
			"required_qty", requiredQty,
			"cached_stock", skuMapping.UpstreamStock,
			"error", syncErr,
		)
		return nil
	}

	// 重新读取最新缓存
	refreshed, err := s.skuMappings.GetByLocalSKUID(localSKUID)
	if err != nil || refreshed == nil {
		logger.Warnw("preorder_stock_check_refresh_failed", "local_sku_id", localSKUID, "error", err)
		return nil
	}
	if refreshed.UpstreamStock < 0 || refreshed.UpstreamStock >= requiredQty {
		return nil
	}
	return mappingcontract.ErrUpstreamStockInsufficient
}

// fullSyncIntervalFloor 强制全量同步的下限：任何情况下两次全量间隔至少 24h，
// 用于发现上游下架/删除（增量模式下这些商品不会再次出现在 updated_after 之后的列表里）。
const fullSyncIntervalFloor = 24 * time.Hour

// fullSyncIntervalSyncMultiplier 全量间隔相对增量同步间隔的倍数。
// 例如增量间隔=6h 时，全量间隔=max(24h, 6h*3)=24h；增量=12h 时，全量=max(24h, 36h)=36h。
const fullSyncIntervalSyncMultiplier = 3

// computeFullSyncInterval 计算当前强制全量同步间隔，跟随后台配置的同步间隔联动。
// 保证 ≥ 24h，避免用户把同步间隔调到 30h 时全量阈值（24h）反而每次都触发。
func (s *Service) computeFullSyncInterval() time.Duration {
	floor := fullSyncIntervalFloor
	if s == nil || s.settings == nil {
		return floor
	}
	syncInterval, err := s.settings.GetUpstreamSyncInterval("")
	if err != nil || syncInterval <= 0 {
		return floor
	}
	scaled := syncInterval * time.Duration(fullSyncIntervalSyncMultiplier)
	if scaled > floor {
		return scaled
	}
	return floor
}

// SyncConnectionStock 按连接批量同步：一次 ListProducts 拉取所有商品，内存匹配映射
func (s *Service) SyncConnectionStock(connectionID uint, connMappings []mappingdomain.Mapping, pageSize int, maxPages int) error {
	conn, err := s.connections.GetByID(connectionID)
	if err != nil || conn == nil {
		return fmt.Errorf("get connection %d: %w", connectionID, err)
	}

	adapter, err := s.connections.GetAdapter(conn)
	if err != nil {
		return fmt.Errorf("get adapter for connection %d: %w", connectionID, err)
	}

	// 读取上次同步时间用于增量同步
	syncCtx := context.Background()
	lastSyncKey := fmt.Sprintf("upstream:last_sync:%d", connectionID)
	lastFullSyncKey := fmt.Sprintf("upstream:last_full_sync:%d", connectionID)
	var updatedAfter *time.Time
	if lastSyncStr, err := cache.GetString(syncCtx, lastSyncKey); err == nil && lastSyncStr != "" {
		if t, err := time.Parse(time.RFC3339, lastSyncStr); err == nil {
			// 往前推 1 分钟作为安全窗口
			safeTime := t.Add(-1 * time.Minute)
			updatedAfter = &safeTime
		}
	}

	// 距离上次全量超过阈值则强制走全量，用于发现上游下架/删除。
	// 全量间隔跟随增量同步间隔联动（≥24h），避免用户把间隔调长后全量反而每次都触发。
	fullSyncInterval := s.computeFullSyncInterval()
	if updatedAfter != nil {
		if lastFullStr, err := cache.GetString(syncCtx, lastFullSyncKey); err == nil && lastFullStr != "" {
			if t, parseErr := time.Parse(time.RFC3339, lastFullStr); parseErr == nil {
				if time.Since(t) >= fullSyncInterval {
					logger.Infow("sync_force_full", "connection_id", connectionID, "last_full_sync", t, "full_sync_interval", fullSyncInterval)
					updatedAfter = nil
				}
			}
		} else {
			// 从未记录过全量时间 → 本次走全量
			updatedAfter = nil
		}
	}

	syncStartTime := time.Now()

	// 批量拉取上游商品（分页）。include_inactive=true 让上游连同已下架商品一起返回，
	// 下游凭此识别"上游已下架"和"上游已删除"两种状态。
	// fetchComplete 表示是否拉满了 result.Total —— 只有完整拉取才允许根据 missing 推断"上游已删除"，
	// 否则上游分页限流/截断/缓存抖动等会导致大量 mapping 被误标为 deleted。
	upstreamProducts := make(map[uint]upstream.UpstreamProduct)
	includesInactive := false
	fetchComplete := false
	expectedTotal := 0
	page := 1
	for {
		// 与导入翻页一致：每页超时要覆盖一次限流重试的等待，避免被 Retry-After 吃光后失败。
		ctx, cancel := context.WithTimeout(syncCtx, 2*time.Minute)
		result, err := adapter.ListProducts(ctx, upstream.ListProductsOpts{
			Page:            page,
			PageSize:        pageSize,
			UpdatedAfter:    updatedAfter,
			IncludeInactive: true,
		})
		cancel()
		if err != nil {
			// 增量拉取失败时回退到全量
			if updatedAfter != nil {
				logger.Warnw("sync_incremental_failed_fallback_full", "connection_id", connectionID, "error", err)
				updatedAfter = nil
				page = 1
				upstreamProducts = make(map[uint]upstream.UpstreamProduct)
				expectedTotal = 0
				continue
			}
			return fmt.Errorf("list upstream products page %d: %w", page, err)
		}

		// 上游回声字段：旧版上游不识别 include_inactive，会返回 false
		if page == 1 {
			includesInactive = result.IncludesInactive
			expectedTotal = result.Total
		}

		for _, p := range result.Items {
			upstreamProducts[p.ID] = p
		}

		if len(upstreamProducts) >= result.Total {
			fetchComplete = true
			break
		}
		if len(result.Items) == 0 {
			// 上游声称 total 还有但本页返回空 —— 视为分页异常截断，不允许进入删除判定
			logger.Warnw("sync_pagination_truncated",
				"connection_id", connectionID,
				"page", page,
				"fetched", len(upstreamProducts),
				"expected_total", result.Total,
			)
			break
		}
		page++
		if page > maxPages {
			logger.Warnw("sync_pagination_max_pages_reached",
				"connection_id", connectionID,
				"max_pages", maxPages,
				"fetched", len(upstreamProducts),
				"expected_total", expectedTotal,
			)
			break
		}
	}

	// 如果是增量同步且无更新，跳过
	if updatedAfter != nil && len(upstreamProducts) == 0 {
		logger.Debugw("sync_skip_no_updates", "connection_id", connectionID)
		// 仍然更新时间戳
		_ = cache.SetString(syncCtx, lastSyncKey, syncStartTime.Format(time.RFC3339), 48*time.Hour)
		return nil
	}

	// 对每个映射执行同步
	now := time.Now()
	isFullSync := updatedAfter == nil
	alwaysFullList := conn.Protocol == constants.ConnectionProtocolDidipifa
	effectiveFullSync := isFullSync || alwaysFullList
	var syncNotifier mappingcontract.ChangeNotifier = s.notifier
	if s.notifier != nil {
		batch := newBatchChangeNotifier(s.notifier)
		defer batch.Flush()
		syncNotifier = batch
	}
	// 分类加价继承 & 变更通知分类展示/已导入分类过滤共用上游分类树。
	var catMap map[uint]upstream.UpstreamCategory
	if adapter != nil {
		if fetchedCats, catErr := s.fetchUpstreamCategoryMap(syncCtx, adapter); catErr == nil {
			catMap = fetchedCats
		}
	}
	categoryParents, parentsOK := deriveUpstreamCategoryParents(conn, catMap)
	if !parentsOK {
		logger.Warnw("sync_skip_price_recalc_category_tree_unavailable", "connection_id", connectionID)
	}
	for i := range connMappings {
		mapping := &connMappings[i]
		upProduct, ok := upstreamProducts[mapping.UpstreamProductID]
		if !ok {
			if !effectiveFullSync {
				// 增量模式下未返回说明没有变化，跳过
				continue
			}
			// 全量模式 + 上游真实支持 include_inactive + 本次拉取完整：
			// 下架商品也应在列表中，仍然 missing 即说明上游已软删除。
			if includesInactive && fetchComplete {
				_ = s.markUpstreamUnavailableWithNotifier(mapping, mappingdomain.UpstreamStatusDeleted, now, catMap, syncNotifier)
				continue
			}
			// didipifa 等仅返回在售商品且支持全量列表的协议（alwaysFullList）：
			// 若本次列表拉取完整，补充单品查询二次确认是否确实已下架/删除，防止分页异常误下架。
			if alwaysFullList && fetchComplete && !includesInactive && adapter != nil {
				probeCtx, probeCancel := context.WithTimeout(syncCtx, 15*time.Second)
				probed, probeErr := adapter.GetProduct(probeCtx, mapping.UpstreamProductID)
				probeCancel()
				if errors.Is(probeErr, upstream.ErrUpstreamProductDeleted) {
					_ = s.markUpstreamUnavailableWithNotifier(mapping, mappingdomain.UpstreamStatusDeleted, now, catMap, syncNotifier)
					continue
				}
				if errors.Is(probeErr, upstream.ErrUpstreamProductUnavailable) || (probeErr == nil && probed != nil && !probed.IsActive) {
					_ = s.markUpstreamUnavailableWithNotifier(mapping, mappingdomain.UpstreamStatusInactive, now, catMap, syncNotifier)
					continue
				}
				if probeErr != nil {
					logger.Warnw("sync_upstream_product_missing_probe_failed",
						"connection_id", connectionID,
						"upstream_product_id", mapping.UpstreamProductID,
						"error", probeErr,
					)
				}
				continue
			}
			// 拉取不完整（分页异常 / 翻页超限）：无法可靠判定"上游已删除"，仅打日志告警避免误下架。
			logger.Warnw("sync_upstream_product_missing_skipped",
				"connection_id", connectionID,
				"upstream_product_id", mapping.UpstreamProductID,
				"local_product_id", mapping.LocalProductID,
				"includes_inactive", includesInactive,
				"fetch_complete", fetchComplete,
			)
			continue
		}
		// 上游 is_active=false → 标记为 inactive
		if !upProduct.IsActive {
			_ = s.markUpstreamUnavailableWithNotifier(mapping, mappingdomain.UpstreamStatusInactive, now, catMap, syncNotifier)
			continue
		}
		s.syncProductFromDataWithNotifier(mapping, conn, &upProduct, &now, categoryParents, parentsOK, catMap, syncNotifier)
	}
	if alwaysFullList {
		var currentMaxID uint
		for id := range upstreamProducts {
			if id > currentMaxID {
				currentMaxID = id
			}
		}
		baselineKey := fmt.Sprintf("upstream:baseline_max_id:%d", connectionID)
		var baselineMaxID uint
		if rawBaseline, err := cache.GetString(syncCtx, baselineKey); err == nil && strings.TrimSpace(rawBaseline) != "" {
			if parsed, parseErr := strconv.ParseUint(strings.TrimSpace(rawBaseline), 10, 64); parseErr == nil {
				baselineMaxID = uint(parsed)
			}
		}
		var dbMaxKnownID uint
		if s.changeLogs != nil {
			dbMaxKnownID, _ = s.changeLogs.GetMaxKnownUpstreamProductID(connectionID)
		}
		knownIDsKey := fmt.Sprintf("upstream:known_ids:%d", connectionID)
		var knownIDSet map[uint]struct{}
		if rawKnown, err := cache.GetString(syncCtx, knownIDsKey); err == nil && strings.TrimSpace(rawKnown) != "" {
			var knownList []uint
			if json.Unmarshal([]byte(rawKnown), &knownList) == nil && len(knownList) > 0 {
				knownIDSet = make(map[uint]struct{}, len(knownList))
				for _, id := range knownList {
					if id > 0 {
						knownIDSet[id] = struct{}{}
					}
				}
			}
		}
		if baselineMaxID == 0 && dbMaxKnownID == 0 && len(knownIDSet) == 0 {
			// 首次全量同步建立商品 ID 基线，不把历史在售商品全部当成新品通知
			if currentMaxID > 0 {
				_ = cache.SetString(syncCtx, baselineKey, strconv.FormatUint(uint64(currentMaxID), 10), 30*24*time.Hour)
			}
		} else {
			s.detectNewUpstreamProductsWithNotifier(connectionID, conn, upstreamProducts, catMap, true, baselineMaxID, knownIDSet, syncNotifier)
			nextBaseline := currentMaxID
			if baselineMaxID > nextBaseline {
				nextBaseline = baselineMaxID
			}
			if dbMaxKnownID > nextBaseline {
				nextBaseline = dbMaxKnownID
			}
			if nextBaseline > 0 {
				_ = cache.SetString(syncCtx, baselineKey, strconv.FormatUint(uint64(nextBaseline), 10), 30*24*time.Hour)
			}
		}
		mergedKnown := make(map[uint]struct{}, len(knownIDSet)+len(upstreamProducts))
		for id := range knownIDSet {
			mergedKnown[id] = struct{}{}
		}
		for id := range upstreamProducts {
			if id > 0 {
				mergedKnown[id] = struct{}{}
			}
		}
		if len(mergedKnown) > 0 {
			knownList := make([]uint, 0, len(mergedKnown))
			for id := range mergedKnown {
				knownList = append(knownList, id)
			}
			if encoded, err := json.Marshal(knownList); err == nil {
				_ = cache.SetString(syncCtx, knownIDsKey, string(encoded), 30*24*time.Hour)
			}
		}
	} else {
		s.detectNewUpstreamProductsWithNotifier(connectionID, conn, upstreamProducts, catMap, isFullSync, 0, nil, syncNotifier)
	}

	// 记录本次同步时间
	_ = cache.SetString(syncCtx, lastSyncKey, syncStartTime.Format(time.RFC3339), 48*time.Hour)
	if isFullSync {
		_ = cache.SetString(syncCtx, lastFullSyncKey, syncStartTime.Format(time.RFC3339), 7*24*time.Hour)
	}

	logger.Infow("sync_connection_stock_done",
		"connection_id", connectionID,
		"mappings", len(connMappings),
		"upstream_fetched", len(upstreamProducts),
		"incremental", !isFullSync,
		"includes_inactive", includesInactive,
		"fetch_complete", fetchComplete,
	)
	return nil
}

func deriveUpstreamCategoryParents(conn *siteconnectiondomain.Connection, catMap map[uint]upstream.UpstreamCategory) (map[uint]uint, bool) {
	if conn == nil || len(conn.CategoryMarkups) == 0 {
		return nil, true
	}
	if len(catMap) == 0 {
		return nil, false
	}
	parents := make(map[uint]uint, len(catMap))
	for id, c := range catMap {
		parents[id] = c.ParentID
	}
	return parents, true
}

// syncProductFromData 使用已拉取的上游数据同步单个映射（不再发 HTTP 请求）
// 调用方应保证 upProduct.IsActive == true（下架/删除分支由 caller 处理）
// applyPrice=false 表示这一轮不能安全改价（例如配置了分类加价但分类树拉取失败）：
// SKU 的库存、上下架、规格照常同步，只有价格保持原样。
func (s *Service) syncProductFromData(mapping *mappingdomain.Mapping, conn *siteconnectiondomain.Connection, upProduct *upstream.UpstreamProduct, now *time.Time, categoryParents map[uint]uint, applyPrice bool, catMap map[uint]upstream.UpstreamCategory) {
	s.syncProductFromDataWithNotifier(mapping, conn, upProduct, now, categoryParents, applyPrice, catMap, s.notifier)
}

func (s *Service) syncProductFromDataWithNotifier(mapping *mappingdomain.Mapping, conn *siteconnectiondomain.Connection, upProduct *upstream.UpstreamProduct, now *time.Time, categoryParents map[uint]uint, applyPrice bool, catMap map[uint]upstream.UpstreamCategory, notifier mappingcontract.ChangeNotifier) {
	// 记录上游分类（分类加价 > 价格档位 > 连接默认）
	mapping.UpstreamCategoryID = upProduct.CategoryID

	// ── 1. 检测商品基础信息变更（标题/交付方式/人工表单/恢复上架，自动放行更新上游渠道信息） ──
	localProduct, err := s.products.GetByID(strconv.FormatUint(uint64(mapping.LocalProductID), 10))
	if err != nil || localProduct == nil {
		return
	}
	baseChanges := collectUpstreamProductBaseChanges(mapping, localProduct, upProduct)

	// ── 2. 检测并自动放行 SKU 与价格变更（价格变动、SKU 增删/规格/上下架） ──
	skuMappings, err := s.skuMappings.ListByProductMapping(mapping.ID)
	if err != nil {
		return
	}

	upstreamSKUMap := make(map[uint]upstream.UpstreamSKU, len(upProduct.SKUs))
	for _, us := range upProduct.SKUs {
		upstreamSKUMap[us.ID] = us
	}

	existingByUpstreamID := make(map[uint]*mappingdomain.SKUMapping, len(skuMappings))
	for i := range skuMappings {
		existingByUpstreamID[skuMappings[i].UpstreamSKUID] = &skuMappings[i]
	}

	var skuChanges []mappingdomain.UpstreamChangeDetail
	for i := range skuMappings {
		upSKU, ok := upstreamSKUMap[skuMappings[i].UpstreamSKUID]
		if !ok {
			if skuMappings[i].UpstreamIsActive {
				skuChanges = append(skuChanges, mappingdomain.UpstreamChangeDetail{
					Field:  "sku_removed",
					Label:  fmt.Sprintf("SKU #%d", skuMappings[i].UpstreamSKUID),
					Before: "上架",
					After:  "上游已删除（本地已自动停用）",
				})
			}
			skuMappings[i].UpstreamIsActive = false
			skuMappings[i].UpstreamStock = 0
			skuMappings[i].StockSyncedAt = now
			_ = s.skuMappings.Update(&skuMappings[i])

			localSKU, _ := s.skus.GetByID(skuMappings[i].LocalSKUID)
			if localSKU != nil && localSKU.IsActive {
				localSKU.IsActive = false
				_ = s.skus.Update(localSKU)
			}
			continue
		}
		upPrice, priceErr := decimal.NewFromString(upSKU.PriceAmount)
		localSKU, _ := s.skus.GetByID(skuMappings[i].LocalSKUID)
		if priceErr != nil {
			if skuMappings[i].UpstreamIsActive != upSKU.IsActive {
				skuChanges = append(skuChanges, mappingdomain.UpstreamChangeDetail{
					Field:  "sku_status",
					Label:  fmt.Sprintf("SKU %s 状态", formatUpstreamSKULabel(upSKU)),
					Before: boolActiveText(skuMappings[i].UpstreamIsActive),
					After:  boolActiveText(upSKU.IsActive),
				})
			}
			skuMappings[i].UpstreamIsActive = upSKU.IsActive
			skuMappings[i].UpstreamStock = upSKU.StockQuantity
			skuMappings[i].StockSyncedAt = now
			_ = s.skuMappings.Update(&skuMappings[i])
			if localSKU != nil {
				localSKU.SpecValuesJSON = upSKU.SpecValues
				localSKU.IsActive = upSKU.IsActive
				_ = s.skus.Update(localSKU)
			}
			continue
		}
		var newLocalPrice *decimal.Decimal
		if conn.AutoSyncPrice && applyPrice {
			val := CalculateLocalPriceForConnection(conn, upPrice, upProduct.CategoryID, categoryParents)
			newLocalPrice = &val
		}
		skuChanges = append(skuChanges, collectUpstreamSKUChanges(&skuMappings[i], localSKU, upSKU, upPrice, newLocalPrice)...)

		skuMappings[i].UpstreamPrice = money.FromDecimal(upPrice.Round(2))
		skuMappings[i].UpstreamIsActive = upSKU.IsActive
		skuMappings[i].UpstreamStock = upSKU.StockQuantity
		skuMappings[i].StockSyncedAt = now
		_ = s.skuMappings.Update(&skuMappings[i])

		if localSKU != nil {
			localSKU.SpecValuesJSON = upSKU.SpecValues
			localSKU.IsActive = upSKU.IsActive
			if newLocalPrice != nil {
				localSKU.PriceAmount = money.FromDecimal(newLocalPrice.Round(2))
				localSKU.CostPriceAmount = money.FromDecimal(convertCurrency(upPrice, conn.ExchangeRate).Round(2))
			}
			_ = s.skus.Update(localSKU)
		}
	}

	if applyPrice {
		for _, upSKU := range upProduct.SKUs {
			if _, exists := existingByUpstreamID[upSKU.ID]; exists {
				continue
			}
			skuPrice, priceErr := decimal.NewFromString(upSKU.PriceAmount)
			if priceErr != nil {
				continue
			}
			localPrice := CalculateLocalPriceForConnection(conn, skuPrice, upProduct.CategoryID, categoryParents)
			newLocalSKU := productdomain.ProductSKU{
				ProductID:       mapping.LocalProductID,
				SKUCode:         upSKU.SKUCode,
				SpecValuesJSON:  upSKU.SpecValues,
				PriceAmount:     money.FromDecimal(localPrice.Round(2)),
				CostPriceAmount: money.FromDecimal(convertCurrency(skuPrice, conn.ExchangeRate).Round(2)),
				IsActive:        upSKU.IsActive,
				SortOrder:       0,
			}
			if err := s.skus.Create(&newLocalSKU); err != nil {
				continue
			}
			skuChanges = append(skuChanges, mappingdomain.UpstreamChangeDetail{
				Field:  "sku_added",
				Label:  fmt.Sprintf("新增 SKU %s", formatUpstreamSKULabel(upSKU)),
				Before: "无",
				After:  fmt.Sprintf("上游价 %s / 本地价 %s", skuPrice.Round(2).StringFixed(2), localPrice.Round(2).StringFixed(2)),
			})
			newMapping := &mappingdomain.SKUMapping{
				ProductMappingID: mapping.ID,
				LocalSKUID:       newLocalSKU.ID,
				UpstreamSKUID:    upSKU.ID,
				UpstreamPrice:    money.FromDecimal(skuPrice.Round(2)),
				UpstreamIsActive: upSKU.IsActive,
				UpstreamStock:    upSKU.StockQuantity,
				StockSyncedAt:    now,
			}
			_ = s.skuMappings.Create(newMapping)
		}
	}

	if len(skuChanges) > 0 {
		if conn.AutoSyncPrice && applyPrice {
			s.recalcProductPrice(localProduct)
		}
		if applyPrice && len(upProduct.WholesalePrices) > 0 {
			_ = s.syncUpstreamWholesalePrices(mapping, localProduct.ID, conn, upProduct, categoryParents)
		}
		s.recordUpstreamChangesWithNotifier(mapping, conn, localProduct, upProduct, skuChanges, conn.AutoSyncPrice && applyPrice, false, catMap, notifier)
	}

	// 商品基础信息变更（标题/交付方式/人工表单/恢复上架）自动更新上游渠道信息并放行，不覆盖本地商品名称；
	// 当上游从不可用状态恢复上架时，若本地商品处于下架状态，同步自动重新上架。
	if len(baseChanges) > 0 {
		wasUnavailable := mapping.UpstreamStatus != mappingdomain.UpstreamStatusActive
		if len(upProduct.Title) > 0 {
			if titleSnapshot := cloneJSONMap(upProduct.Title); len(titleSnapshot) > 0 {
				mapping.UpstreamTitleJSON = titleSnapshot
			}
		}
		if len(upProduct.Description) > 0 {
			if descSnapshot := cloneJSONMap(upProduct.Description); len(descSnapshot) > 0 {
				mapping.UpstreamDescriptionJSON = descSnapshot
			}
		}
		if len(upProduct.Content) > 0 {
			if contentSnapshot := cloneJSONMap(upProduct.Content); len(contentSnapshot) > 0 {
				mapping.UpstreamContentJSON = contentSnapshot
			}
		}
		upFulfillment := upProduct.FulfillmentType
		if upFulfillment != constants.FulfillmentTypeAuto {
			upFulfillment = constants.FulfillmentTypeManual
		}
		mapping.UpstreamFulfillmentType = upFulfillment
		mapping.UpstreamStatus = mappingdomain.UpstreamStatusActive
		mapping.LastSyncedAt = now
		_ = s.mappings.Update(mapping)
		s.recordUpstreamChangesWithNotifier(mapping, conn, localProduct, upProduct, baseChanges, false, false, catMap, notifier)

		needProductUpdate := false
		if wasUnavailable && localProduct != nil && !localProduct.IsActive {
			localProduct.IsActive = true
			needProductUpdate = true
		}
		if localProduct != nil && upProduct.ManualFormSchema != nil && !equalJSONValue(localProduct.ManualFormSchemaJSON, upProduct.ManualFormSchema) {
			localProduct.ManualFormSchemaJSON = cloneJSONMap(upProduct.ManualFormSchema)
			needProductUpdate = true
		}
		if needProductUpdate {
			_ = s.products.Update(localProduct)
		}
		return
	}

	if len(mapping.UpstreamTitleJSON) == 0 {
		if titleSnapshot := cloneJSONMap(upProduct.Title); len(titleSnapshot) > 0 {
			mapping.UpstreamTitleJSON = titleSnapshot
		}
	}
	mapping.LastSyncedAt = now
	_ = s.mappings.Update(mapping)
}

func (s *Service) recordUpstreamChanges(
	mapping *mappingdomain.Mapping,
	conn *siteconnectiondomain.Connection,
	localProduct *productdomain.Product,
	upProduct *upstream.UpstreamProduct,
	changes []mappingdomain.UpstreamChangeDetail,
	priceApplied bool,
	pendingConfirm bool,
) {
	s.recordUpstreamChangesWithCategories(mapping, conn, localProduct, upProduct, changes, priceApplied, pendingConfirm, nil)
}

func (s *Service) recordUpstreamChangesWithCategories(
	mapping *mappingdomain.Mapping,
	conn *siteconnectiondomain.Connection,
	localProduct *productdomain.Product,
	upProduct *upstream.UpstreamProduct,
	changes []mappingdomain.UpstreamChangeDetail,
	priceApplied bool,
	pendingConfirm bool,
	catMap map[uint]upstream.UpstreamCategory,
) {
	s.recordUpstreamChangesWithNotifier(mapping, conn, localProduct, upProduct, changes, priceApplied, pendingConfirm, catMap, s.notifier)
}

func (s *Service) recordUpstreamChangesWithNotifier(
	mapping *mappingdomain.Mapping,
	conn *siteconnectiondomain.Connection,
	localProduct *productdomain.Product,
	upProduct *upstream.UpstreamProduct,
	changes []mappingdomain.UpstreamChangeDetail,
	priceApplied bool,
	pendingConfirm bool,
	catMap map[uint]upstream.UpstreamCategory,
	notifier mappingcontract.ChangeNotifier,
) {
	if s == nil || mapping == nil || len(changes) == 0 {
		return
	}
	connName := fmt.Sprintf("#%d", mapping.ConnectionID)
	if conn != nil && strings.TrimSpace(conn.Name) != "" {
		connName = strings.TrimSpace(conn.Name)
	}
	productTitle := fmt.Sprintf("#%d", mapping.LocalProductID)
	if localProduct != nil {
		if t := pickLocalizedTitle(localProduct.TitleJSON); t != "" {
			productTitle = t
		}
	}
	if upProduct != nil && len(upProduct.Title) > 0 && productTitle == fmt.Sprintf("#%d", mapping.LocalProductID) {
		if t := pickLocalizedTitle(upProduct.Title); t != "" {
			productTitle = t
		}
	}

	upstreamCatID := mapping.UpstreamCategoryID
	if upProduct != nil && upProduct.CategoryID > 0 {
		upstreamCatID = upProduct.CategoryID
	}
	if conn != nil && !evaluateConnectionRule(conn.MonitorReceiveMode, conn.MonitorCategoryIDs, upstreamCatID, catMap) {
		return
	}
	notifyMatched := true
	if conn != nil {
		notifyMatched = evaluateConnectionRule(conn.NotifyPushMode, conn.NotifyCategoryIDs, upstreamCatID, catMap)
	}
	categoryName := s.resolveUpstreamChangeCategoryName(upstreamCatID, catMap, localProduct)

	changeType := classifyUpstreamChangeType(changes)
	lines := make([]string, 0, len(changes))
	for _, item := range changes {
		if item.Before != "" && item.After != "" {
			lines = append(lines, fmt.Sprintf("- %s：%s -> %s", item.Label, item.Before, item.After))
		} else {
			lines = append(lines, fmt.Sprintf("- %s：%s", item.Label, item.After))
		}
	}
	summary := strings.Join(lines, "\n")
	if pendingConfirm && s.changeLogs != nil {
		if dup, err := s.changeLogs.HasSimilarChangeLog(mapping.ID, summary); err == nil && dup {
			return
		}
	}
	syncStatus := resolveUpstreamSyncStatus(changeType, changes, priceApplied, pendingConfirm)

	if s.changeLogs != nil {
		details := jsonmap.JSON{"items": changes}
		if beforeSnap := s.captureRollbackSnapshot(mapping.LocalProductID); beforeSnap != nil {
			details["before_snapshot"] = beforeSnap
		}
		_ = s.changeLogs.CreateChangeLog(&mappingdomain.UpstreamChangeLog{
			ConnectionID:       mapping.ConnectionID,
			ConnectionName:     connName,
			MappingID:          mapping.ID,
			LocalProductID:     mapping.LocalProductID,
			UpstreamProductID:  mapping.UpstreamProductID,
			UpstreamCategoryID: upstreamCatID,
			CategoryName:       categoryName,
			IsImportedCategory: true,
			NotifyMatched:      notifyMatched,
			ProductTitle:       productTitle,
			ChangeType:         changeType,
			SyncStatus:         syncStatus,
			Summary:            summary,
			DetailsJSON:        details,
			IsRead:             false,
		})
	}
	if notifier != nil && notifyMatched {
		_ = notifier.NotifyUpstreamProductChange(mappingcontract.UpstreamChangeNotification{
			MappingID:         mapping.ID,
			ConnectionName:    connName,
			CategoryName:      categoryName,
			LocalProductID:    mapping.LocalProductID,
			UpstreamProductID: mapping.UpstreamProductID,
			ProductTitle:      productTitle,
			ChangeType:        changeType,
			ChangeTypeLabel:   upstreamChangeTypeLabel(changeType),
			ChangesSummary:    summary,
		})
	}
}

func (s *Service) resolveUpstreamChangeCategoryName(upstreamCatID uint, catMap map[uint]upstream.UpstreamCategory, localProduct *productdomain.Product) string {
	if upstreamCatID > 0 && len(catMap) > 0 {
		if upCat, ok := catMap[upstreamCatID]; ok {
			if name := pickLocalizedTitle(upCat.Name); name != "" {
				return name
			}
		}
	}
	if s != nil && s.categories != nil && localProduct != nil && localProduct.CategoryID > 0 {
		if cat, err := s.categories.GetByID(strconv.FormatUint(uint64(localProduct.CategoryID), 10)); err == nil && cat != nil {
			if name := pickLocalizedTitle(cat.NameJSON); name != "" {
				return name
			}
		}
	}
	if upstreamCatID > 0 {
		return fmt.Sprintf("分类 #%d", upstreamCatID)
	}
	return "未分类"
}

func evaluateConnectionRule(mode string, selectedIDs []uint, upstreamCatID uint, catMap map[uint]upstream.UpstreamCategory) bool {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "none":
		return false
	case "selected_categories":
		if upstreamCatID == 0 || len(selectedIDs) == 0 {
			return false
		}
		selectedSet := make(map[uint]struct{}, len(selectedIDs))
		for _, id := range selectedIDs {
			if id > 0 {
				selectedSet[id] = struct{}{}
			}
		}
		return isUpstreamCategoryImported(upstreamCatID, selectedSet, catMap)
	default:
		return true
	}
}

func isUpstreamCategoryImported(upstreamCatID uint, importedCatSet map[uint]struct{}, catMap map[uint]upstream.UpstreamCategory) bool {
	if upstreamCatID == 0 || len(importedCatSet) == 0 {
		return false
	}
	curr := upstreamCatID
	visited := make(map[uint]struct{}, 4)
	for curr > 0 {
		if _, ok := importedCatSet[curr]; ok {
			return true
		}
		if _, seen := visited[curr]; seen {
			break
		}
		visited[curr] = struct{}{}
		cat, ok := catMap[curr]
		if !ok {
			break
		}
		curr = cat.ParentID
	}
	return false
}

func collectUpstreamProductBaseChanges(mapping *mappingdomain.Mapping, localProduct *productdomain.Product, upProduct *upstream.UpstreamProduct) []mappingdomain.UpstreamChangeDetail {
	var changes []mappingdomain.UpstreamChangeDetail
	if mapping == nil || upProduct == nil {
		return changes
	}
	if mapping.UpstreamStatus != mappingdomain.UpstreamStatusActive {
		afterText := "上游已恢复上架"
		if localProduct != nil && !localProduct.IsActive {
			afterText = "上游已恢复上架（本地已自动重新上架）"
		}
		changes = append(changes, mappingdomain.UpstreamChangeDetail{
			Field:  "status",
			Label:  "商品状态",
			Before: upstreamStatusText(mapping.UpstreamStatus),
			After:  afterText,
		})
	}
	if len(mapping.UpstreamTitleJSON) > 0 && len(upProduct.Title) > 0 {
		oldTitle := pickLocalizedTitle(mapping.UpstreamTitleJSON)
		newTitle := pickLocalizedTitle(upProduct.Title)
		if !equalJSONValue(mapping.UpstreamTitleJSON, upProduct.Title) && oldTitle != "" && newTitle != "" {
			changes = append(changes, mappingdomain.UpstreamChangeDetail{
				Field:  "title",
				Label:  "上游商品名称",
				Before: oldTitle,
				After:  newTitle,
			})
		}
	}
	upFulfillment := upProduct.FulfillmentType
	if upFulfillment != constants.FulfillmentTypeAuto {
		upFulfillment = constants.FulfillmentTypeManual
	}
	if mapping.UpstreamFulfillmentType != "" && mapping.UpstreamFulfillmentType != upFulfillment {
		changes = append(changes, mappingdomain.UpstreamChangeDetail{
			Field:  "fulfillment_type",
			Label:  "交付方式",
			Before: mapping.UpstreamFulfillmentType,
			After:  upFulfillment,
		})
	}
	if localProduct != nil && upProduct.ManualFormSchema != nil && !equalJSONValue(localProduct.ManualFormSchemaJSON, upProduct.ManualFormSchema) {
		changes = append(changes, mappingdomain.UpstreamChangeDetail{
			Field:  "manual_form",
			Label:  "人工交付表单",
			Before: "旧表单配置",
			After:  "上游已更新表单字段",
		})
	}
	return changes
}

func collectUpstreamSKUChanges(
	skuMapping *mappingdomain.SKUMapping,
	localSKU *productdomain.ProductSKU,
	upSKU upstream.UpstreamSKU,
	upPrice decimal.Decimal,
	newLocalPrice *decimal.Decimal,
) []mappingdomain.UpstreamChangeDetail {
	var changes []mappingdomain.UpstreamChangeDetail
	if skuMapping == nil {
		return changes
	}
	skuLabel := formatUpstreamSKULabel(upSKU)
	if skuMapping.UpstreamIsActive != upSKU.IsActive {
		changes = append(changes, mappingdomain.UpstreamChangeDetail{
			Field:  "sku_status",
			Label:  fmt.Sprintf("SKU %s 状态", skuLabel),
			Before: boolActiveText(skuMapping.UpstreamIsActive),
			After:  boolActiveText(upSKU.IsActive),
		})
	}
	oldUpPrice := skuMapping.UpstreamPrice.Decimal.Round(2)
	newUpPrice := upPrice.Round(2)
	if !oldUpPrice.Equal(newUpPrice) {
		afterStr := newUpPrice.StringFixed(2)
		if newLocalPrice != nil && localSKU != nil {
			afterStr = fmt.Sprintf("%s（本地售价 %s -> %s）", newUpPrice.StringFixed(2), localSKU.PriceAmount.Decimal.Round(2).StringFixed(2), newLocalPrice.Round(2).StringFixed(2))
		}
		changes = append(changes, mappingdomain.UpstreamChangeDetail{
			Field:  "sku_price",
			Label:  fmt.Sprintf("SKU %s 价格", skuLabel),
			Before: oldUpPrice.StringFixed(2),
			After:  afterStr,
		})
	}
	if localSKU != nil && len(upSKU.SpecValues) > 0 && !equalJSONValue(localSKU.SpecValuesJSON, upSKU.SpecValues) {
		changes = append(changes, mappingdomain.UpstreamChangeDetail{
			Field:  "sku_spec",
			Label:  fmt.Sprintf("SKU %s 规格", skuLabel),
			Before: formatSpecMap(localSKU.SpecValuesJSON),
			After:  formatSpecMap(upSKU.SpecValues),
		})
	}
	return changes
}

func resolveUpstreamSyncStatus(changeType string, changes []mappingdomain.UpstreamChangeDetail, priceApplied bool, pendingConfirm bool) string {
	if changeType == mappingdomain.UpstreamChangeTypeDeleted || changeType == mappingdomain.UpstreamChangeTypeInactive {
		return mappingdomain.UpstreamSyncStatusUnavailableSynced
	}
	if pendingConfirm {
		return mappingdomain.UpstreamSyncStatusPendingApply
	}
	for _, c := range changes {
		if c.Field == "sku_price" && !priceApplied {
			return mappingdomain.UpstreamSyncStatusPriceSkipped
		}
	}
	return mappingdomain.UpstreamSyncStatusSynced
}

func classifyUpstreamChangeType(changes []mappingdomain.UpstreamChangeDetail) string {
	if len(changes) == 0 {
		return mappingdomain.UpstreamChangeTypeInfo
	}
	hasPrice, hasSKU, hasInfo := false, false, false
	for _, c := range changes {
		switch c.Field {
		case "status":
			if strings.Contains(c.After, "删除") {
				return mappingdomain.UpstreamChangeTypeDeleted
			}
			if strings.Contains(c.After, "下架") {
				return mappingdomain.UpstreamChangeTypeInactive
			}
			if strings.Contains(c.After, "恢复") {
				return mappingdomain.UpstreamChangeTypeReactivated
			}
			hasInfo = true
		case "sku_price":
			hasPrice = true
		case "sku_added", "sku_removed", "sku_status", "sku_spec":
			hasSKU = true
		default:
			hasInfo = true
		}
	}
	kinds := 0
	if hasPrice {
		kinds++
	}
	if hasSKU {
		kinds++
	}
	if hasInfo {
		kinds++
	}
	if kinds > 1 {
		return mappingdomain.UpstreamChangeTypeMixed
	}
	if hasPrice {
		return mappingdomain.UpstreamChangeTypePrice
	}
	if hasSKU {
		return mappingdomain.UpstreamChangeTypeSKU
	}
	return mappingdomain.UpstreamChangeTypeInfo
}

func upstreamChangeTypeLabel(changeType string) string {
	switch changeType {
	case mappingdomain.UpstreamChangeTypeDeleted:
		return "上游已删除"
	case mappingdomain.UpstreamChangeTypeInactive:
		return "上游已下架"
	case mappingdomain.UpstreamChangeTypeReactivated:
		return "上游恢复上架"
	case mappingdomain.UpstreamChangeTypePrice:
		return "价格变更"
	case mappingdomain.UpstreamChangeTypeSKU:
		return "SKU 变更"
	case mappingdomain.UpstreamChangeTypeMixed:
		return "多项变更"
	case mappingdomain.UpstreamChangeTypeNewProduct:
		return "上游新增商品"
	default:
		return "信息变更"
	}
}

func (s *Service) detectNewUpstreamProducts(
	connectionID uint,
	conn *siteconnectiondomain.Connection,
	upstreamProducts map[uint]upstream.UpstreamProduct,
	catMap map[uint]upstream.UpstreamCategory,
	isFullSync bool,
) {
	s.detectNewUpstreamProductsWithBaseline(connectionID, conn, upstreamProducts, catMap, isFullSync, 0)
}

func (s *Service) detectNewUpstreamProductsWithBaseline(
	connectionID uint,
	conn *siteconnectiondomain.Connection,
	upstreamProducts map[uint]upstream.UpstreamProduct,
	catMap map[uint]upstream.UpstreamCategory,
	isFullSync bool,
	baselineMaxID uint,
) {
	s.detectNewUpstreamProductsWithKnownSet(connectionID, conn, upstreamProducts, catMap, isFullSync, baselineMaxID, nil)
}

func (s *Service) detectNewUpstreamProductsWithKnownSet(
	connectionID uint,
	conn *siteconnectiondomain.Connection,
	upstreamProducts map[uint]upstream.UpstreamProduct,
	catMap map[uint]upstream.UpstreamCategory,
	isFullSync bool,
	baselineMaxID uint,
	knownIDSet map[uint]struct{},
) {
	s.detectNewUpstreamProductsWithNotifier(connectionID, conn, upstreamProducts, catMap, isFullSync, baselineMaxID, knownIDSet, s.notifier)
}

func (s *Service) detectNewUpstreamProductsWithNotifier(
	connectionID uint,
	conn *siteconnectiondomain.Connection,
	upstreamProducts map[uint]upstream.UpstreamProduct,
	catMap map[uint]upstream.UpstreamCategory,
	isFullSync bool,
	baselineMaxID uint,
	knownIDSet map[uint]struct{},
	notifier mappingcontract.ChangeNotifier,
) {
	if s == nil || s.changeLogs == nil || len(upstreamProducts) == 0 {
		return
	}
	mappedIDs, err := s.mappings.ListUpstreamIDsByConnection(connectionID)
	if err != nil {
		return
	}
	mappedSet := make(map[uint]struct{}, len(mappedIDs))
	for _, id := range mappedIDs {
		mappedSet[id] = struct{}{}
	}
	importedCats, _ := s.mappings.ListUpstreamCategoryIDsByConnection(connectionID)
	importedCatSet := make(map[uint]struct{}, len(importedCats))
	for _, cid := range importedCats {
		if cid > 0 {
			importedCatSet[cid] = struct{}{}
		}
	}

	var maxKnownID uint
	if isFullSync {
		dbMaxKnownID, err := s.changeLogs.GetMaxKnownUpstreamProductID(connectionID)
		if err != nil {
			dbMaxKnownID = 0
		}
		maxKnownID = dbMaxKnownID
		if baselineMaxID > maxKnownID {
			maxKnownID = baselineMaxID
		}
		if maxKnownID == 0 && len(knownIDSet) == 0 {
			return
		}
	}

	connName := fmt.Sprintf("#%d", connectionID)
	if conn != nil && strings.TrimSpace(conn.Name) != "" {
		connName = strings.TrimSpace(conn.Name)
	}

	for _, upProduct := range upstreamProducts {
		if !upProduct.IsActive {
			continue
		}
		if _, exists := mappedSet[upProduct.ID]; exists {
			continue
		}
		if isFullSync {
			if len(knownIDSet) > 0 {
				if _, seenBefore := knownIDSet[upProduct.ID]; seenBefore {
					continue
				}
			} else if upProduct.ID <= maxKnownID {
				continue
			}
		}
		existsLog, err := s.changeLogs.HasNewProductChangeLog(connectionID, upProduct.ID)
		if err != nil || existsLog {
			continue
		}

		title := pickLocalizedTitle(upProduct.Title)
		if title == "" {
			title = fmt.Sprintf("上游商品 #%d", upProduct.ID)
		}
		if conn != nil && !evaluateConnectionRule(conn.MonitorReceiveMode, conn.MonitorCategoryIDs, upProduct.CategoryID, catMap) {
			continue
		}
		notifyMatched := true
		if conn != nil {
			notifyMatched = evaluateConnectionRule(conn.NotifyPushMode, conn.NotifyCategoryIDs, upProduct.CategoryID, catMap)
		}
		categoryName := s.resolveUpstreamChangeCategoryName(upProduct.CategoryID, catMap, nil)
		inImported := isUpstreamCategoryImported(upProduct.CategoryID, importedCatSet, catMap)

		skuCount := len(upProduct.SKUs)
		priceSummary := summarizeUpstreamPriceRange(upProduct)
		fulfillment := upProduct.FulfillmentType
		if fulfillment != constants.FulfillmentTypeAuto {
			fulfillment = constants.FulfillmentTypeManual
		}

		details := []mappingdomain.UpstreamChangeDetail{
			{
				Field:  "new_product",
				Label:  "上游新增",
				Before: "未导入",
				After:  fmt.Sprintf("%d 个 SKU / 上游价 %s / %s", skuCount, priceSummary, fulfillment),
			},
		}
		summary := fmt.Sprintf("- 上游新增商品：%s（%d 个 SKU，上游价 %s，%s）", title, skuCount, priceSummary, fulfillment)

		_ = s.changeLogs.CreateChangeLog(&mappingdomain.UpstreamChangeLog{
			ConnectionID:       connectionID,
			ConnectionName:     connName,
			MappingID:          0,
			LocalProductID:     0,
			UpstreamProductID:  upProduct.ID,
			UpstreamCategoryID: upProduct.CategoryID,
			CategoryName:       categoryName,
			IsImportedCategory: inImported,
			NotifyMatched:      notifyMatched,
			ProductTitle:       title,
			ChangeType:         mappingdomain.UpstreamChangeTypeNewProduct,
			SyncStatus:         mappingdomain.UpstreamSyncStatusPendingImport,
			Summary:            summary,
			DetailsJSON:        jsonmap.JSON{"items": details},
			IsRead:             false,
		})
		if notifier != nil && notifyMatched {
			_ = notifier.NotifyUpstreamProductChange(mappingcontract.UpstreamChangeNotification{
				MappingID:         0,
				ConnectionName:    connName,
				CategoryName:      categoryName,
				LocalProductID:    0,
				UpstreamProductID: upProduct.ID,
				ProductTitle:      title,
				ChangeType:        mappingdomain.UpstreamChangeTypeNewProduct,
				ChangeTypeLabel:   "上游新增商品",
				ChangesSummary:    summary,
			})
		}
	}
}

func summarizeUpstreamPriceRange(upProduct upstream.UpstreamProduct) string {
	var minPrice, maxPrice *decimal.Decimal
	for _, sku := range upProduct.SKUs {
		p, err := decimal.NewFromString(strings.TrimSpace(sku.PriceAmount))
		if err != nil {
			continue
		}
		p = p.Round(2)
		if minPrice == nil || p.LessThan(*minPrice) {
			v := p
			minPrice = &v
		}
		if maxPrice == nil || p.GreaterThan(*maxPrice) {
			v := p
			maxPrice = &v
		}
	}
	if minPrice == nil {
		if p, err := decimal.NewFromString(strings.TrimSpace(upProduct.PriceAmount)); err == nil {
			return p.Round(2).StringFixed(2)
		}
		return "-"
	}
	if maxPrice != nil && !maxPrice.Equal(*minPrice) {
		return fmt.Sprintf("%s ~ %s", minPrice.StringFixed(2), maxPrice.StringFixed(2))
	}
	return minPrice.StringFixed(2)
}

func upstreamStatusText(status string) string {
	switch status {
	case mappingdomain.UpstreamStatusDeleted:
		return "已删除"
	case mappingdomain.UpstreamStatusInactive:
		return "已下架"
	default:
		return "正常上架"
	}
}

func boolActiveText(active bool) string {
	if active {
		return "上架"
	}
	return "下架"
}

func formatUpstreamSKULabel(sku upstream.UpstreamSKU) string {
	if spec := formatSpecMap(sku.SpecValues); spec != "" {
		return fmt.Sprintf("#%d(%s)", sku.ID, spec)
	}
	if strings.TrimSpace(sku.SKUCode) != "" {
		return fmt.Sprintf("#%d(%s)", sku.ID, strings.TrimSpace(sku.SKUCode))
	}
	return fmt.Sprintf("#%d", sku.ID)
}

func formatSpecMap(raw map[string]interface{}) string {
	if len(raw) == 0 {
		return ""
	}
	parts := make([]string, 0, len(raw))
	for _, v := range raw {
		s := strings.TrimSpace(fmt.Sprintf("%v", v))
		if s != "" && s != "<nil>" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, "/")
}

func cloneJSONMap(src jsonmap.JSON) jsonmap.JSON {
	if len(src) == 0 {
		return nil
	}
	out := make(jsonmap.JSON, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}

func pickLocalizedTitle(raw jsonmap.JSON) string {
	for _, key := range []string{"zh-CN", "zh-TW", "en-US"} {
		if v, ok := raw[key]; ok {
			if s := strings.TrimSpace(fmt.Sprintf("%v", v)); s != "" && s != "<nil>" {
				return s
			}
		}
	}
	for _, v := range raw {
		if s := strings.TrimSpace(fmt.Sprintf("%v", v)); s != "" && s != "<nil>" {
			return s
		}
	}
	return ""
}

func equalJSONValue(a, b interface{}) bool {
	ab, errA := json.Marshal(a)
	bb, errB := json.Marshal(b)
	if errA != nil || errB != nil {
		return false
	}
	return string(ab) == string(bb)
}

type batchChangeNotifier struct {
	inner  mappingcontract.ChangeNotifier
	mu     sync.Mutex
	order  []string
	groups map[string][]mappingcontract.UpstreamChangeNotification
}

func newBatchChangeNotifier(inner mappingcontract.ChangeNotifier) *batchChangeNotifier {
	return &batchChangeNotifier{
		inner:  inner,
		groups: make(map[string][]mappingcontract.UpstreamChangeNotification),
	}
}

func (b *batchChangeNotifier) NotifyUpstreamProductChange(input mappingcontract.UpstreamChangeNotification) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	key := strings.TrimSpace(input.ConnectionName) + "|" + strings.TrimSpace(input.ChangeType)
	if _, exists := b.groups[key]; !exists {
		b.order = append(b.order, key)
	}
	b.groups[key] = append(b.groups[key], input)
	return nil
}

func (b *batchChangeNotifier) Flush() {
	if b == nil || b.inner == nil {
		return
	}
	b.mu.Lock()
	order := b.order
	groups := b.groups
	b.order = nil
	b.groups = make(map[string][]mappingcontract.UpstreamChangeNotification)
	b.mu.Unlock()

	for _, key := range order {
		items := groups[key]
		if len(items) == 0 {
			continue
		}
		if len(items) == 1 {
			_ = b.inner.NotifyUpstreamProductChange(items[0])
			continue
		}
		_ = b.inner.NotifyUpstreamProductChange(mergeUpstreamChangeNotifications(items))
	}
}

func mergeUpstreamChangeNotifications(items []mappingcontract.UpstreamChangeNotification) mappingcontract.UpstreamChangeNotification {
	first := items[0]
	catSeen := make(map[string]struct{})
	cats := make([]string, 0)
	for _, item := range items {
		cat := strings.TrimSpace(item.CategoryName)
		if cat == "" {
			continue
		}
		if _, ok := catSeen[cat]; !ok {
			catSeen[cat] = struct{}{}
			cats = append(cats, cat)
		}
	}
	categoryLabel := first.CategoryName
	if len(cats) > 0 && len(cats) <= 3 {
		categoryLabel = strings.Join(cats, "、")
	} else if len(cats) > 3 {
		categoryLabel = fmt.Sprintf("%s 等 %d 个分类", strings.Join(cats[:3], "、"), len(cats))
	}

	const maxLines = 20
	lines := make([]string, 0, min(len(items), maxLines)+1)
	for i, item := range items {
		if i >= maxLines {
			lines = append(lines, fmt.Sprintf("...其余 %d 个商品已省略，请在后台「上游监控」查看详情", len(items)-maxLines))
			break
		}
		summary := strings.ReplaceAll(strings.TrimSpace(item.ChangesSummary), "\n", "; ")
		if item.LocalProductID > 0 {
			lines = append(lines, fmt.Sprintf("• %s (本地 #%d / 上游 #%d)：%s", item.ProductTitle, item.LocalProductID, item.UpstreamProductID, summary))
		} else {
			lines = append(lines, fmt.Sprintf("• %s (上游 #%d)：%s", item.ProductTitle, item.UpstreamProductID, summary))
		}
	}

	return mappingcontract.UpstreamChangeNotification{
		MappingID:         first.MappingID,
		ConnectionName:    first.ConnectionName,
		CategoryName:      categoryLabel,
		LocalProductID:    first.LocalProductID,
		UpstreamProductID: first.UpstreamProductID,
		ProductTitle:      fmt.Sprintf("批量变更汇总（共 %d 个商品）", len(items)),
		ChangeType:        first.ChangeType,
		ChangeTypeLabel:   fmt.Sprintf("%s（批量共 %d 项）", first.ChangeTypeLabel, len(items)),
		ChangesSummary:    strings.Join(lines, "\n"),
	}
}
