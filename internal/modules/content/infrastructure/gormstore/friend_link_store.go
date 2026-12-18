package gormstore

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/dujiao-next/internal/modules/content/contract"
	"github.com/dujiao-next/internal/modules/content/domain"
	"github.com/dujiao-next/internal/persistence/gormutil"
	"gorm.io/gorm"
)

// FriendLinkStore 使用 GORM 持久化友情链接。
type FriendLinkStore struct {
	db *gorm.DB
}

var _ contract.FriendLinkStore = (*FriendLinkStore)(nil)

// NewFriendLinkStore 创建友情链接持久化适配器。
func NewFriendLinkStore(db *gorm.DB) *FriendLinkStore {
	return &FriendLinkStore{db: db}
}

func (s *FriendLinkStore) List(ctx context.Context, query contract.FriendLinkQuery) ([]domain.FriendLink, int64, error) {
	links := make([]domain.FriendLink, 0)
	statement := withContext(s.db, ctx).Model(&domain.FriendLink{}).Where("deleted_at IS NULL")

	if status := strings.TrimSpace(query.Status); status != "" {
		statement = statement.Where("status = ?", status)
	}
	if search := strings.TrimSpace(query.Search); search != "" {
		like := "%" + strings.ToLower(search) + "%"
		statement = statement.Where(
			"(LOWER(name) LIKE ? OR LOWER(url) LIKE ? OR LOWER(description) LIKE ?)",
			like, like, like,
		)
	}

	var total int64
	if err := statement.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	statement = gormutil.ApplyPagination(statement, query.Page, query.PageSize)
	if err := statement.Order("sort_order ASC, id DESC").Find(&links).Error; err != nil {
		return nil, 0, err
	}
	return links, total, nil
}

func (s *FriendLinkStore) ListApproved(ctx context.Context) ([]domain.FriendLink, error) {
	links := make([]domain.FriendLink, 0)
	err := withContext(s.db, ctx).
		Where("status = ? AND deleted_at IS NULL", domain.FriendLinkStatusApproved).
		Order("sort_order ASC, id ASC").
		Find(&links).Error
	return links, err
}

func (s *FriendLinkStore) GetByID(ctx context.Context, id uint) (*domain.FriendLink, error) {
	if id == 0 {
		return nil, nil
	}
	var link domain.FriendLink
	if err := withContext(s.db, ctx).Where("deleted_at IS NULL").First(&link, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &link, nil
}

func (s *FriendLinkStore) Create(ctx context.Context, link *domain.FriendLink) error {
	return withContext(s.db, ctx).Create(link).Error
}

func (s *FriendLinkStore) Update(ctx context.Context, link *domain.FriendLink) error {
	return withContext(s.db, ctx).Save(link).Error
}

func (s *FriendLinkStore) UpdateStatus(ctx context.Context, id uint, status, reviewNote string) error {
	return withContext(s.db, ctx).
		Model(&domain.FriendLink{}).
		Where("id = ? AND deleted_at IS NULL", id).
		Updates(map[string]interface{}{
			"status":      status,
			"review_note": reviewNote,
			"updated_at":  time.Now(),
		}).Error
}

func (s *FriendLinkStore) Delete(ctx context.Context, id uint) error {
	now := time.Now()
	return withContext(s.db, ctx).
		Model(&domain.FriendLink{}).
		Where("id = ? AND deleted_at IS NULL", id).
		Update("deleted_at", &now).Error
}

func (s *FriendLinkStore) CountByNormalizedURL(ctx context.Context, normalizedURL string, statuses []string, excludeID *uint) (int64, error) {
	statement := withContext(s.db, ctx).
		Model(&domain.FriendLink{}).
		Where("normalized_url = ? AND deleted_at IS NULL", normalizedURL)
	if len(statuses) > 0 {
		statement = statement.Where("status IN ?", statuses)
	}
	if excludeID != nil && *excludeID > 0 {
		statement = statement.Where("id != ?", *excludeID)
	}
	var count int64
	if err := statement.Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

func (s *FriendLinkStore) CountByStatus(ctx context.Context, status string) (int64, error) {
	var count int64
	err := withContext(s.db, ctx).
		Model(&domain.FriendLink{}).
		Where("status = ? AND deleted_at IS NULL", status).
		Count(&count).Error
	return count, err
}

func (s *FriendLinkStore) CountPendingByIP(ctx context.Context, ip string) (int64, error) {
	var count int64
	err := withContext(s.db, ctx).
		Model(&domain.FriendLink{}).
		Where("status = ? AND applicant_ip = ? AND deleted_at IS NULL", domain.FriendLinkStatusPending, ip).
		Count(&count).Error
	return count, err
}
