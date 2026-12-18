package gormstore

import (
	"errors"
	"strings"
	"time"

	mappingcontract "github.com/dujiao-next/internal/modules/catalog/mapping/contract"
	mappingdomain "github.com/dujiao-next/internal/modules/catalog/mapping/domain"
	"github.com/dujiao-next/internal/persistence/gormutil"

	"gorm.io/gorm"
)

// MappingStore 是 Catalog 上游映射端口的 GORM 实现。
type MappingStore struct {
	db *gorm.DB
}

var _ mappingcontract.MappingRepository = (*MappingStore)(nil)
var _ mappingcontract.UpstreamChangeLogRepository = (*MappingStore)(nil)

func NewMappingStore(db *gorm.DB) *MappingStore {
	return &MappingStore{db: db}
}

// WithTx 绑定事务
func (r *MappingStore) WithTx(tx *gorm.DB) *MappingStore {
	if tx == nil {
		return r
	}
	return NewMappingStore(tx)
}

// BindTx 将事务内 store 暴露为导入用例所需的窄写入端口。
func (r *MappingStore) BindTx(tx *gorm.DB) mappingcontract.MappingRepository {
	return r.WithTx(tx)
}

func (r *MappingStore) GetByID(id uint) (*mappingdomain.Mapping, error) {
	var m mappingdomain.Mapping
	if err := r.db.Where("product_mappings.deleted_at IS NULL").Preload("Connection", "deleted_at IS NULL").Preload("Product", "deleted_at IS NULL").First(&m, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &m, nil
}

func (r *MappingStore) GetByLocalProductID(productID uint) (*mappingdomain.Mapping, error) {
	var m mappingdomain.Mapping
	if err := r.db.Where("deleted_at IS NULL AND local_product_id = ?", productID).First(&m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &m, nil
}

func (r *MappingStore) GetByConnectionAndUpstreamID(connectionID, upstreamProductID uint) (*mappingdomain.Mapping, error) {
	var m mappingdomain.Mapping
	if err := r.db.Where("deleted_at IS NULL AND connection_id = ? AND upstream_product_id = ?", connectionID, upstreamProductID).First(&m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &m, nil
}

func (r *MappingStore) Create(mapping *mappingdomain.Mapping) error {
	return r.db.Create(mapping).Error
}

func (r *MappingStore) Update(mapping *mappingdomain.Mapping) error {
	return r.db.Save(mapping).Error
}

// UpdateUpstreamCategoryID 只写 upstream_category_id 一列，供回填旧映射使用。
func (r *MappingStore) UpdateUpstreamCategoryID(id uint, upstreamCategoryID uint) error {
	return r.db.Model(&mappingdomain.Mapping{}).
		Where("id = ? AND deleted_at IS NULL", id).
		UpdateColumn("upstream_category_id", upstreamCategoryID).Error
}

func (r *MappingStore) Delete(id uint) error {
	return r.db.Model(&mappingdomain.Mapping{}).
		Where("id = ? AND deleted_at IS NULL", id).
		Update("deleted_at", time.Now()).Error
}

// DeleteByLocalProduct 删除指定本地商品的所有映射及其 SKU 映射
func (r *MappingStore) DeleteByLocalProduct(productID uint) error {
	// 先删除关联的 SKU 映射
	if err := r.db.Where("product_mapping_id IN (?)",
		r.db.Model(&mappingdomain.Mapping{}).Select("id").Where("deleted_at IS NULL AND local_product_id = ?", productID),
	).Where("deleted_at IS NULL").Model(&mappingdomain.SKUMapping{}).Update("deleted_at", time.Now()).Error; err != nil {
		return err
	}
	return r.db.Model(&mappingdomain.Mapping{}).
		Where("deleted_at IS NULL AND local_product_id = ?", productID).
		Update("deleted_at", time.Now()).Error
}

func (r *MappingStore) List(filter mappingcontract.ListFilter) ([]mappingdomain.Mapping, int64, error) {
	var mappings []mappingdomain.Mapping
	var total int64

	q := r.db.Model(&mappingdomain.Mapping{}).Where("product_mappings.deleted_at IS NULL")
	if filter.ConnectionID > 0 {
		q = q.Where("connection_id = ?", filter.ConnectionID)
	}
	if filter.CategoryID > 0 {
		q = q.Where(
			"product_mappings.local_product_id IN (SELECT id FROM products WHERE deleted_at IS NULL AND (category_id = ? OR category_id IN (SELECT id FROM categories WHERE parent_id = ? AND deleted_at IS NULL)))",
			filter.CategoryID, filter.CategoryID,
		)
	}
	if filter.UpstreamStatus != "" {
		q = q.Where("upstream_status = ?", filter.UpstreamStatus)
	}
	if filter.ProductStatus == "active" {
		q = q.Where("product_mappings.is_active = ?", true)
	} else if filter.ProductStatus == "inactive" {
		q = q.Where("product_mappings.is_active = ?", false)
	}
	if filter.Search != "" {
		like := "%" + filter.Search + "%"
		condition, argCount := gormutil.BuildLocalizedLikeCondition(r.db, nil, []string{"title_json"})
		q = q.Where(
			"product_mappings.local_product_id IN (SELECT id FROM products WHERE deleted_at IS NULL AND ("+condition+"))",
			gormutil.RepeatLikeArgs(like, argCount)...,
		)
	}

	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	q = q.
		Preload("Connection", "deleted_at IS NULL").
		Preload("Product", "deleted_at IS NULL").
		Preload("Product.SKUs", "deleted_at IS NULL").
		Order("created_at DESC")
	if filter.Page > 0 && filter.PageSize > 0 {
		q = q.Offset((filter.Page - 1) * filter.PageSize).Limit(filter.PageSize)
	}

	if err := q.Find(&mappings).Error; err != nil {
		return nil, 0, err
	}

	return mappings, total, nil
}

func (r *MappingStore) ListActiveByConnection(connectionID uint) ([]mappingdomain.Mapping, error) {
	var mappings []mappingdomain.Mapping
	if err := r.db.Where("deleted_at IS NULL AND connection_id = ? AND is_active = ?", connectionID, true).Find(&mappings).Error; err != nil {
		return nil, err
	}
	return mappings, nil
}

func (r *MappingStore) ListAllActive() ([]mappingdomain.Mapping, error) {
	var mappings []mappingdomain.Mapping
	if err := r.db.Where("deleted_at IS NULL AND is_active = ?", true).Preload("Connection", "deleted_at IS NULL").Find(&mappings).Error; err != nil {
		return nil, err
	}
	return mappings, nil
}

func (r *MappingStore) ListByLocalProductIDs(productIDs []uint) ([]mappingdomain.Mapping, error) {
	if len(productIDs) == 0 {
		return nil, nil
	}
	var mappings []mappingdomain.Mapping
	if err := r.db.Preload("Connection", "deleted_at IS NULL").Where("deleted_at IS NULL AND local_product_id IN ?", productIDs).Find(&mappings).Error; err != nil {
		return nil, err
	}
	return mappings, nil
}

func (r *MappingStore) ListUpstreamIDsByConnection(connectionID uint) ([]uint, error) {
	var ids []uint
	if err := r.db.Model(&mappingdomain.Mapping{}).
		Where("deleted_at IS NULL AND connection_id = ?", connectionID).
		Pluck("upstream_product_id", &ids).Error; err != nil {
		return nil, err
	}
	return ids, nil
}

func (r *MappingStore) ListUpstreamCategoryIDsByConnection(connectionID uint) ([]uint, error) {
	var ids []uint
	if err := r.db.Model(&mappingdomain.Mapping{}).
		Where("deleted_at IS NULL AND connection_id = ? AND upstream_category_id > 0", connectionID).
		Distinct("upstream_category_id").
		Pluck("upstream_category_id", &ids).Error; err != nil {
		return nil, err
	}
	return ids, nil
}

func (r *MappingStore) CreateChangeLog(log *mappingdomain.UpstreamChangeLog) error {
	if log == nil {
		return nil
	}
	return r.db.Create(log).Error
}

func (r *MappingStore) GetChangeLogByID(id uint) (*mappingdomain.UpstreamChangeLog, error) {
	var item mappingdomain.UpstreamChangeLog
	if err := r.db.First(&item, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &item, nil
}

func (r *MappingStore) UpdateChangeLog(log *mappingdomain.UpstreamChangeLog) error {
	if log == nil {
		return nil
	}
	return r.db.Save(log).Error
}

func (r *MappingStore) HasNewProductChangeLog(connectionID, upstreamProductID uint) (bool, error) {
	var count int64
	if err := r.db.Model(&mappingdomain.UpstreamChangeLog{}).
		Where("connection_id = ? AND upstream_product_id = ? AND change_type = ?", connectionID, upstreamProductID, mappingdomain.UpstreamChangeTypeNewProduct).
		Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

func (r *MappingStore) HasSimilarChangeLog(mappingID uint, summary string) (bool, error) {
	if mappingID == 0 || strings.TrimSpace(summary) == "" {
		return false, nil
	}
	var count int64
	if err := r.db.Model(&mappingdomain.UpstreamChangeLog{}).
		Where("mapping_id = ? AND summary = ? AND sync_status IN ?", mappingID, summary, []string{
			mappingdomain.UpstreamSyncStatusPendingApply,
			mappingdomain.UpstreamSyncStatusKept,
		}).
		Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

func (r *MappingStore) GetMaxKnownUpstreamProductID(connectionID uint) (uint, error) {
	var maxMapped uint
	if err := r.db.Model(&mappingdomain.Mapping{}).
		Where("deleted_at IS NULL AND connection_id = ?", connectionID).
		Select("COALESCE(MAX(upstream_product_id), 0)").
		Scan(&maxMapped).Error; err != nil {
		return 0, err
	}
	var maxLogged uint
	if err := r.db.Model(&mappingdomain.UpstreamChangeLog{}).
		Where("connection_id = ? AND change_type = ?", connectionID, mappingdomain.UpstreamChangeTypeNewProduct).
		Select("COALESCE(MAX(upstream_product_id), 0)").
		Scan(&maxLogged).Error; err != nil {
		return 0, err
	}
	if maxLogged > maxMapped {
		return maxLogged, nil
	}
	return maxMapped, nil
}

func (r *MappingStore) ListChangeLogs(filter mappingcontract.UpstreamChangeLogFilter) ([]mappingdomain.UpstreamChangeLog, int64, error) {
	query := r.db.Model(&mappingdomain.UpstreamChangeLog{})
	if filter.ConnectionID > 0 {
		query = query.Where("connection_id = ?", filter.ConnectionID)
	}
	if changeType := strings.TrimSpace(filter.ChangeType); changeType != "" && changeType != "all" {
		query = query.Where("change_type = ?", changeType)
	}
	if syncStatus := strings.TrimSpace(filter.SyncStatus); syncStatus != "" && syncStatus != "all" {
		query = query.Where("sync_status = ?", syncStatus)
	}
	if catName := strings.TrimSpace(filter.CategoryName); catName != "" && catName != "all" {
		query = query.Where("category_name LIKE ?", "%"+catName+"%")
	}
	if filter.OnlyImportedCategories != nil && *filter.OnlyImportedCategories {
		query = query.Where("is_imported_category = ?", true)
	}
	if filter.NotifyMatched != nil {
		query = query.Where("notify_matched = ?", *filter.NotifyMatched)
	}
	if filter.IsRead != nil {
		query = query.Where("is_read = ?", *filter.IsRead)
	}
	if search := strings.TrimSpace(filter.Search); search != "" {
		like := "%" + search + "%"
		query = query.Where("product_title LIKE ? OR summary LIKE ? OR connection_name LIKE ? OR category_name LIKE ?", like, like, like, like)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	page := filter.Page
	if page < 1 {
		page = 1
	}
	pageSize := filter.PageSize
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}

	var items []mappingdomain.UpstreamChangeLog
	if err := query.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&items).Error; err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *MappingStore) MarkChangeLogsRead(ids []uint) error {
	return r.MarkChangeLogsReadByConnection(0, ids)
}

func (r *MappingStore) MarkChangeLogsReadByConnection(connectionID uint, ids []uint) error {
	query := r.db.Model(&mappingdomain.UpstreamChangeLog{}).Where("is_read = ?", false)
	if connectionID > 0 {
		query = query.Where("connection_id = ?", connectionID)
	}
	if len(ids) > 0 {
		query = query.Where("id IN ?", ids)
	}
	return query.Update("is_read", true).Error
}

func (r *MappingStore) CountUnreadChangeLogs() (int64, error) {
	return r.CountUnreadChangeLogsFiltered(false)
}

func (r *MappingStore) CountUnreadChangeLogsFiltered(onlyImported bool) (int64, error) {
	query := r.db.Model(&mappingdomain.UpstreamChangeLog{}).Where("is_read = ?", false)
	if onlyImported {
		query = query.Where("is_imported_category = ?", true)
	}
	var count int64
	if err := query.Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

func (r *MappingStore) CountUnreadChangeLogsByNotify(onlyNotifyMatched bool) (int64, error) {
	query := r.db.Model(&mappingdomain.UpstreamChangeLog{}).Where("is_read = ?", false)
	if onlyNotifyMatched {
		query = query.Where("notify_matched = ?", true)
	}
	var count int64
	if err := query.Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

func (r *MappingStore) SummarizeChangeLogsByConnection() ([]mappingdomain.UpstreamChangeLogConnectionSummary, error) {
	var items []mappingdomain.UpstreamChangeLogConnectionSummary
	err := r.db.Model(&mappingdomain.UpstreamChangeLog{}).
		Select(
			"connection_id, COUNT(*) AS total_count, "+
				"SUM(CASE WHEN is_read = ? THEN 1 ELSE 0 END) AS unread_count, "+
				"SUM(CASE WHEN sync_status = ? THEN 1 ELSE 0 END) AS pending_import_count, "+
				"SUM(CASE WHEN sync_status = ? THEN 1 ELSE 0 END) AS pending_apply_count",
			false,
			mappingdomain.UpstreamSyncStatusPendingImport,
			mappingdomain.UpstreamSyncStatusPendingApply,
		).
		Group("connection_id").
		Scan(&items).Error
	if err != nil {
		return nil, err
	}
	return items, nil
}
