package application

import (
	"encoding/json"
	"errors"
	"strconv"

	"github.com/dujiao-next/internal/constants"
	mappingcontract "github.com/dujiao-next/internal/modules/catalog/mapping/contract"
	mappingdomain "github.com/dujiao-next/internal/modules/catalog/mapping/domain"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"
)

// 文件组织约定:
//   service.go       — 端口/错误/装配 + 基础查询与 CRUD
//   import.go        — 单品导入 + 上游元数据列表 + 图片下载
//   batch_import.go  — 批量导入与上游分类自动创建
//   sync.go          — 同步流程（单品 / 全量库存 / 下单前兜底）
//   markup.go        — 加价重算
//   pricing.go       — 汇率与加价换算

type Options struct {
	Mappings     mappingcontract.MappingRepository
	SKUMappings  mappingcontract.SKUMappingRepository
	Products     mappingcontract.ProductRepository
	SKUs         mappingcontract.SKURepository
	Categories   mappingcontract.CategoryRepository
	Connections  mappingcontract.ConnectionProvider
	Media        mappingcontract.MediaRecorder
	Transactions mappingcontract.UnitOfWork
	ChangeLogs   mappingcontract.UpstreamChangeLogRepository
	Notifier     mappingcontract.ChangeNotifier
}

// Service 承载本地商品与上游站点之间的映射用例。
type Service struct {
	mappings        mappingcontract.MappingRepository
	skuMappings     mappingcontract.SKUMappingRepository
	products        mappingcontract.ProductRepository
	skus            mappingcontract.SKURepository
	categories      mappingcontract.CategoryRepository
	connections     mappingcontract.ConnectionProvider
	media           mappingcontract.MediaRecorder
	transactions    mappingcontract.UnitOfWork
	changeLogs      mappingcontract.UpstreamChangeLogRepository
	notifier        mappingcontract.ChangeNotifier
	categoryCreator mappingcontract.CategoryCreator
	settings        mappingcontract.SettingsProvider
}

func NewService(options Options) (*Service, error) {
	if options.Media == nil {
		return nil, mappingcontract.ErrMediaRecorderRequired
	}
	return &Service{
		mappings:     options.Mappings,
		skuMappings:  options.SKUMappings,
		products:     options.Products,
		skus:         options.SKUs,
		categories:   options.Categories,
		connections:  options.Connections,
		media:        options.Media,
		transactions: options.Transactions,
		changeLogs:   options.ChangeLogs,
		notifier:     options.Notifier,
	}, nil
}

// SetCategoryCreator 注入分类创建端口（装配时调用）。
func (s *Service) SetCategoryCreator(creator mappingcontract.CategoryCreator) {
	s.categoryCreator = creator
}

// SetSettings 注入设置端口（用于读取上游同步动态配置）。
func (s *Service) SetSettings(settings mappingcontract.SettingsProvider) {
	s.settings = settings
}

// SetChangeNotifier 注入上游商品变更通知端口。
func (s *Service) SetChangeNotifier(notifier mappingcontract.ChangeNotifier) {
	s.notifier = notifier
}

// GetByID 获取映射详情
func (s *Service) GetByID(id uint) (*mappingdomain.Mapping, error) {
	return s.mappings.GetByID(id)
}

// List 列表查询映射
func (s *Service) List(filter mappingcontract.ListFilter) ([]mappingdomain.Mapping, int64, error) {
	return s.mappings.List(filter)
}

// SetActive 启用/禁用映射
func (s *Service) SetActive(id uint, active bool) error {
	mapping, err := s.mappings.GetByID(id)
	if err != nil {
		return err
	}
	if mapping == nil {
		return mappingcontract.ErrMappingNotFound
	}
	mapping.IsActive = active
	return s.mappings.Update(mapping)
}

// Delete 删除映射（不删除本地商品）
func (s *Service) Delete(id uint) error {
	mapping, err := s.mappings.GetByID(id)
	if err != nil {
		return err
	}
	if mapping == nil {
		return mappingcontract.ErrMappingNotFound
	}

	// 删除 SKU 映射
	if err := s.skuMappings.DeleteByProductMapping(id); err != nil {
		return err
	}

	// 还原本地商品状态：取消映射标记、交付类型改回 manual、自动下架
	if mapping.LocalProductID > 0 {
		localProduct, err := s.products.GetByID(strconv.FormatUint(uint64(mapping.LocalProductID), 10))
		if err == nil && localProduct != nil {
			localProduct.IsMapped = false
			if localProduct.FulfillmentType == constants.FulfillmentTypeUpstream {
				localProduct.FulfillmentType = constants.FulfillmentTypeManual
				localProduct.IsActive = false // 下架，防止用户下单后无法交付
			}
			_ = s.products.Update(localProduct)
		}
	}

	return s.mappings.Delete(id)
}

// GetSKUMappings 获取映射的 SKU 映射列表
func (s *Service) GetSKUMappings(mappingID uint) ([]mappingdomain.SKUMapping, error) {
	return s.skuMappings.ListByProductMapping(mappingID)
}

// GetMappedUpstreamIDs 获取指定连接下所有已映射的上游商品 ID
func (s *Service) GetMappedUpstreamIDs(connectionID uint) ([]uint, error) {
	return s.mappings.ListUpstreamIDsByConnection(connectionID)
}

// ListChangeLogs 分页查询上游商品变更记录。
func (s *Service) ListChangeLogs(filter mappingcontract.UpstreamChangeLogFilter) ([]mappingdomain.UpstreamChangeLog, int64, error) {
	if s.changeLogs == nil {
		return []mappingdomain.UpstreamChangeLog{}, 0, nil
	}
	return s.changeLogs.ListChangeLogs(filter)
}

// MarkChangeLogsRead 标记上游商品变更记录为已读（ids 为空表示全部已读）。
func (s *Service) MarkChangeLogsRead(ids []uint) error {
	return s.MarkChangeLogsReadByConnection(0, ids)
}

// MarkChangeLogsReadByConnection 按供应商连接标记上游商品变更记录为已读（connectionID=0 表示全部连接）。
func (s *Service) MarkChangeLogsReadByConnection(connectionID uint, ids []uint) error {
	if s.changeLogs == nil {
		return nil
	}
	return s.changeLogs.MarkChangeLogsReadByConnection(connectionID, ids)
}

// CountUnreadChangeLogs 统计未读上游商品变更记录数。
func (s *Service) CountUnreadChangeLogs() (int64, error) {
	return s.CountUnreadChangeLogsByScope("all")
}

// CountUnreadChangeLogsByScope 按作用域（notify 按供应商推送勾选规则统计；all 返回全部未读）统计未读记录数。
func (s *Service) CountUnreadChangeLogsByScope(scope string) (int64, error) {
	if s.changeLogs == nil {
		return 0, nil
	}
	if scope == "notify" {
		return s.changeLogs.CountUnreadChangeLogsByNotify(true)
	}
	return s.changeLogs.CountUnreadChangeLogs()
}

// SummarizeChangeLogsByConnection 统计每个上游供应商的变更数量。
func (s *Service) SummarizeChangeLogsByConnection() ([]mappingdomain.UpstreamChangeLogConnectionSummary, error) {
	if s.changeLogs == nil {
		return []mappingdomain.UpstreamChangeLogConnectionSummary{}, nil
	}
	return s.changeLogs.SummarizeChangeLogsByConnection()
}

// NotifyOnlyImportedCategories 返回当前是否开启了“仅通知已导入分类的变更”。
func (s *Service) NotifyOnlyImportedCategories() bool {
	if s == nil || s.settings == nil {
		return false
	}
	return s.settings.UpstreamNotifyOnlyImportedCategories()
}

// ImportFromChangeLog 按当前默认导入惯例（自动创建/匹配分类、沿用连接汇率加价、不拉取图片）上架变更记录中的上游新商品。
func (s *Service) ImportFromChangeLog(changeLogID uint) (*mappingdomain.Mapping, error) {
	if s.changeLogs == nil {
		return nil, mappingcontract.ErrMappingNotFound
	}
	logItem, err := s.changeLogs.GetChangeLogByID(changeLogID)
	if err != nil {
		return nil, err
	}
	if logItem == nil {
		return nil, mappingcontract.ErrMappingNotFound
	}

	if logItem.SyncStatus == mappingdomain.UpstreamSyncStatusRolledBack && logItem.LocalProductID > 0 && s.products != nil {
		if err := s.products.QuickUpdate(strconv.FormatUint(uint64(logItem.LocalProductID), 10), map[string]interface{}{
			"is_active": true,
		}); err != nil {
			return nil, err
		}
		if logItem.MappingID > 0 && s.mappings != nil {
			if m, err := s.mappings.GetByID(logItem.MappingID); err == nil && m != nil && !m.IsActive {
				m.IsActive = true
				_ = s.mappings.Update(m)
			}
		}
		logItem.SyncStatus = mappingdomain.UpstreamSyncStatusImported
		logItem.IsRead = true
		_ = s.changeLogs.UpdateChangeLog(logItem)
		if logItem.MappingID > 0 {
			return s.mappings.GetByID(logItem.MappingID)
		}
		return nil, nil
	}

	mapping, err := s.ImportUpstreamProductWithAutoCategory(logItem.ConnectionID, logItem.UpstreamProductID, 0, "", true)
	if errors.Is(err, mappingcontract.ErrUpstreamProductNoCategory) && s.categories != nil {
		if fallbackCat, catErr := s.categories.GetBySlug("test"); catErr == nil && fallbackCat != nil && fallbackCat.ID > 0 {
			mapping, err = s.ImportUpstreamProductWithAutoCategory(logItem.ConnectionID, logItem.UpstreamProductID, fallbackCat.ID, "", false)
		}
	}
	if err != nil {
		// 如果此前已经通过其他入口导入过，仍确保上架并同步记录状态
		if existing, getErr := s.mappings.GetByConnectionAndUpstreamID(logItem.ConnectionID, logItem.UpstreamProductID); getErr == nil && existing != nil {
			if existing.LocalProductID > 0 && s.products != nil {
				_ = s.products.QuickUpdate(strconv.FormatUint(uint64(existing.LocalProductID), 10), map[string]interface{}{
					"is_active": true,
				})
			}
			if !existing.IsActive {
				existing.IsActive = true
				_ = s.mappings.Update(existing)
			}
			logItem.MappingID = existing.ID
			logItem.LocalProductID = existing.LocalProductID
			logItem.SyncStatus = mappingdomain.UpstreamSyncStatusImported
			logItem.IsRead = true
			_ = s.changeLogs.UpdateChangeLog(logItem)
			return existing, nil
		}
		return nil, err
	}

	if mapping != nil {
		logItem.MappingID = mapping.ID
		logItem.LocalProductID = mapping.LocalProductID
		if mapping.LocalProductID > 0 && s.products != nil {
			_ = s.products.QuickUpdate(strconv.FormatUint(uint64(mapping.LocalProductID), 10), map[string]interface{}{
				"is_active": true,
			})
		}
	}
	logItem.SyncStatus = mappingdomain.UpstreamSyncStatusImported
	logItem.IsRead = true
	_ = s.changeLogs.UpdateChangeLog(logItem)
	return mapping, nil
}

type upstreamSKURollbackSnapshot struct {
	ID              uint         `json:"id"`
	SKUCode         string       `json:"sku_code"`
	PriceAmount     money.Amount `json:"price_amount"`
	CostPriceAmount money.Amount `json:"cost_price_amount"`
	SpecValuesJSON  jsonmap.JSON `json:"spec_values_json"`
	IsActive        bool         `json:"is_active"`
}

type upstreamRollbackSnapshot struct {
	IsActive             bool                          `json:"is_active"`
	PriceAmount          money.Amount                  `json:"price_amount"`
	CostPriceAmount      money.Amount                  `json:"cost_price_amount"`
	FulfillmentType      string                        `json:"fulfillment_type"`
	PurchaseType         string                        `json:"purchase_type"`
	MinPurchaseQuantity  int                           `json:"min_purchase_quantity"`
	MaxPurchaseQuantity  int                           `json:"max_purchase_quantity"`
	TitleJSON            jsonmap.JSON                  `json:"title_json"`
	DescriptionJSON      jsonmap.JSON                  `json:"description_json"`
	ContentJSON          jsonmap.JSON                  `json:"content_json"`
	InstructionsJSON     jsonmap.JSON                  `json:"instructions_json"`
	ManualFormSchemaJSON jsonmap.JSON                  `json:"manual_form_schema_json"`
	SKUs                 []upstreamSKURollbackSnapshot `json:"skus"`
}

func (s *Service) captureRollbackSnapshot(localProductID uint) map[string]interface{} {
	if localProductID == 0 || s.products == nil {
		return nil
	}
	prod, err := s.products.GetByID(strconv.FormatUint(uint64(localProductID), 10))
	if err != nil || prod == nil {
		return nil
	}
	snap := upstreamRollbackSnapshot{
		IsActive:             prod.IsActive,
		PriceAmount:          prod.PriceAmount,
		CostPriceAmount:      prod.CostPriceAmount,
		FulfillmentType:      prod.FulfillmentType,
		PurchaseType:         prod.PurchaseType,
		MinPurchaseQuantity:  prod.MinPurchaseQuantity,
		MaxPurchaseQuantity:  prod.MaxPurchaseQuantity,
		TitleJSON:            prod.TitleJSON,
		DescriptionJSON:      prod.DescriptionJSON,
		ContentJSON:          prod.ContentJSON,
		InstructionsJSON:     prod.InstructionsJSON,
		ManualFormSchemaJSON: prod.ManualFormSchemaJSON,
	}
	if s.skus != nil {
		if skus, err := s.skus.ListByProduct(localProductID, false); err == nil {
			for _, sku := range skus {
				snap.SKUs = append(snap.SKUs, upstreamSKURollbackSnapshot{
					ID:              sku.ID,
					SKUCode:         sku.SKUCode,
					PriceAmount:     sku.PriceAmount,
					CostPriceAmount: sku.CostPriceAmount,
					SpecValuesJSON:  sku.SpecValuesJSON,
					IsActive:        sku.IsActive,
				})
			}
		}
	}
	raw, err := json.Marshal(snap)
	if err != nil {
		return nil
	}
	var out map[string]interface{}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil
	}
	return out
}

// ApplyFromChangeLog 站长确认后立即将上游修改同步应用到本地商品与 SKU，并记录回调快照。
func (s *Service) ApplyFromChangeLog(changeLogID uint) error {
	if s.changeLogs == nil {
		return mappingcontract.ErrMappingNotFound
	}
	logItem, err := s.changeLogs.GetChangeLogByID(changeLogID)
	if err != nil {
		return err
	}
	if logItem == nil || logItem.MappingID == 0 {
		return mappingcontract.ErrMappingNotFound
	}
	if snap := s.captureRollbackSnapshot(logItem.LocalProductID); snap != nil {
		if logItem.DetailsJSON == nil {
			logItem.DetailsJSON = jsonmap.JSON{}
		}
		logItem.DetailsJSON["rollback_snapshot"] = snap
		if _, exists := logItem.DetailsJSON["before_snapshot"]; !exists {
			logItem.DetailsJSON["before_snapshot"] = snap
		}
	}
	if err := s.SyncProduct(logItem.MappingID); err != nil {
		return err
	}
	logItem.SyncStatus = mappingdomain.UpstreamSyncStatusApplied
	logItem.IsRead = true
	return s.changeLogs.UpdateChangeLog(logItem)
}

// KeepAsIsFromChangeLog 站长选择保持原样，不将此次上游改动应用到本地。
func (s *Service) KeepAsIsFromChangeLog(changeLogID uint) error {
	if s.changeLogs == nil {
		return mappingcontract.ErrMappingNotFound
	}
	logItem, err := s.changeLogs.GetChangeLogByID(changeLogID)
	if err != nil {
		return err
	}
	if logItem == nil {
		return mappingcontract.ErrMappingNotFound
	}
	logItem.SyncStatus = mappingdomain.UpstreamSyncStatusKept
	logItem.IsRead = true
	return s.changeLogs.UpdateChangeLog(logItem)
}

// RollbackFromChangeLog 站长选择回调：下架刚上架的新品或恢复应用前的本地商品快照。
func (s *Service) RollbackFromChangeLog(changeLogID uint) error {
	if s.changeLogs == nil {
		return mappingcontract.ErrMappingNotFound
	}
	logItem, err := s.changeLogs.GetChangeLogByID(changeLogID)
	if err != nil {
		return err
	}
	if logItem == nil {
		return mappingcontract.ErrMappingNotFound
	}

	if logItem.ChangeType == mappingdomain.UpstreamChangeTypeNewProduct {
		localProductID := logItem.LocalProductID
		mappingID := logItem.MappingID
		if (localProductID == 0 || mappingID == 0) && s.mappings != nil {
			var found *mappingdomain.Mapping
			if mappingID > 0 {
				found, _ = s.mappings.GetByID(mappingID)
			} else if logItem.ConnectionID > 0 && logItem.UpstreamProductID > 0 {
				found, _ = s.mappings.GetByConnectionAndUpstreamID(logItem.ConnectionID, logItem.UpstreamProductID)
			}
			if found != nil {
				mappingID = found.ID
				localProductID = found.LocalProductID
			}
		}
		if localProductID == 0 {
			return mappingcontract.ErrMappingNotFound
		}
		if s.products != nil {
			if err := s.products.QuickUpdate(strconv.FormatUint(uint64(localProductID), 10), map[string]interface{}{
				"is_active": false,
			}); err != nil {
				return err
			}
		}
		if mappingID > 0 && s.mappings != nil {
			if m, err := s.mappings.GetByID(mappingID); err == nil && m != nil && m.IsActive {
				m.IsActive = false
				_ = s.mappings.Update(m)
			}
		}
		logItem.LocalProductID = localProductID
		logItem.MappingID = mappingID
	} else if logItem.LocalProductID > 0 && s.products != nil {
		rawSnap, ok := logItem.DetailsJSON["rollback_snapshot"]
		if !ok || rawSnap == nil {
			rawSnap, ok = logItem.DetailsJSON["before_snapshot"]
		}
		if ok && rawSnap != nil {
			if rawBytes, err := json.Marshal(rawSnap); err == nil {
				var snap upstreamRollbackSnapshot
				if err := json.Unmarshal(rawBytes, &snap); err == nil {
					if prod, err := s.products.GetByID(strconv.FormatUint(uint64(logItem.LocalProductID), 10)); err == nil && prod != nil {
						prod.IsActive = snap.IsActive
						prod.PriceAmount = snap.PriceAmount
						prod.CostPriceAmount = snap.CostPriceAmount
						if len(snap.TitleJSON) > 0 {
							prod.TitleJSON = snap.TitleJSON
						}
						if len(snap.DescriptionJSON) > 0 {
							prod.DescriptionJSON = snap.DescriptionJSON
						}
						if len(snap.ContentJSON) > 0 {
							prod.ContentJSON = snap.ContentJSON
						}
						if len(snap.InstructionsJSON) > 0 {
							prod.InstructionsJSON = snap.InstructionsJSON
						}
						if len(snap.ManualFormSchemaJSON) > 0 {
							prod.ManualFormSchemaJSON = snap.ManualFormSchemaJSON
						}
						_ = s.products.Update(prod)
					}
					if s.skus != nil {
						for _, skuSnap := range snap.SKUs {
							if sku, err := s.skus.GetByID(skuSnap.ID); err == nil && sku != nil {
								sku.PriceAmount = skuSnap.PriceAmount
								sku.CostPriceAmount = skuSnap.CostPriceAmount
								if len(skuSnap.SpecValuesJSON) > 0 {
									sku.SpecValuesJSON = skuSnap.SpecValuesJSON
								}
								sku.IsActive = skuSnap.IsActive
								_ = s.skus.Update(sku)
							}
						}
					}
				}
			}
		} else if logItem.ChangeType == mappingdomain.UpstreamChangeTypeInactive || logItem.ChangeType == mappingdomain.UpstreamChangeTypeDeleted {
			_ = s.products.QuickUpdate(strconv.FormatUint(uint64(logItem.LocalProductID), 10), map[string]interface{}{
				"is_active": true,
			})
		}
	}

	logItem.SyncStatus = mappingdomain.UpstreamSyncStatusRolledBack
	logItem.IsRead = true
	return s.changeLogs.UpdateChangeLog(logItem)
}
