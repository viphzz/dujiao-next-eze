package gormstore

import (
	"errors"
	"strings"

	"github.com/dujiao-next/internal/modules/support/contract"
	"github.com/dujiao-next/internal/modules/support/domain"

	"gorm.io/gorm"
)

// Store 基于 GORM 实现在线客服持久化仓储。
type Store struct {
	db *gorm.DB
}

// New 创建客服仓储实例。
func New(db *gorm.DB) *Store {
	return &Store{db: db}
}

func (s *Store) CreateSession(session *domain.Session) error {
	if session == nil {
		return nil
	}
	return s.db.Create(session).Error
}

func (s *Store) GetBySessionKey(sessionKey string) (*domain.Session, error) {
	var item domain.Session
	if err := s.db.Where("session_key = ?", sessionKey).First(&item).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &item, nil
}

func (s *Store) GetByID(id uint) (*domain.Session, error) {
	var item domain.Session
	if err := s.db.First(&item, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &item, nil
}

func (s *Store) UpdateSession(session *domain.Session) error {
	if session == nil {
		return nil
	}
	return s.db.Save(session).Error
}

func (s *Store) CountByStatus(status string) (int64, error) {
	var count int64
	if err := s.db.Model(&domain.Session{}).Where("status = ?", status).Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

func (s *Store) CountQueueAhead(sessionID uint) (int64, error) {
	var count int64
	if err := s.db.Model(&domain.Session{}).
		Where("status = ? AND id <= ?", domain.SessionStatusQueued, sessionID).
		Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

func (s *Store) HasOpenSessionByIPHash(ipHash string) (bool, error) {
	if strings.TrimSpace(ipHash) == "" {
		return false, nil
	}
	var count int64
	if err := s.db.Model(&domain.Session{}).
		Where("client_ip_hash = ? AND status IN ?", ipHash, []string{domain.SessionStatusActive, domain.SessionStatusQueued}).
		Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

func (s *Store) ListOldestQueued(limit int) ([]domain.Session, error) {
	if limit <= 0 {
		limit = 20
	}
	var items []domain.Session
	if err := s.db.Where("status = ?", domain.SessionStatusQueued).
		Order("id ASC").
		Limit(limit).
		Find(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}

func (s *Store) ListOpenSessions() ([]domain.Session, error) {
	var items []domain.Session
	if err := s.db.Where("status IN ?", []string{domain.SessionStatusActive, domain.SessionStatusQueued}).
		Order("id ASC").
		Find(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}

func (s *Store) ListSessionsAdmin(filter contract.SessionListFilter) ([]domain.Session, int64, error) {
	query := s.db.Model(&domain.Session{})
	if status := strings.TrimSpace(filter.Status); status != "" && status != "all" {
		query = query.Where("status = ?", status)
	}
	if search := strings.TrimSpace(filter.Search); search != "" {
		like := "%" + search + "%"
		query = query.Where("visitor_label LIKE ? OR session_key LIKE ?", like, like)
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

	var items []domain.Session
	if err := query.Order("unread_for_admin DESC, updated_at DESC, id DESC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&items).Error; err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (s *Store) CountTotalUnreadForAdmin() (int64, error) {
	var total int64
	if err := s.db.Model(&domain.Session{}).
		Where("unread_for_admin > 0").
		Select("COALESCE(SUM(unread_for_admin), 0)").
		Scan(&total).Error; err != nil {
		return 0, err
	}
	return total, nil
}

func (s *Store) CreateMessage(msg *domain.Message) error {
	if msg == nil {
		return nil
	}
	return s.db.Create(msg).Error
}

func (s *Store) ListMessagesAfter(sessionID uint, afterID uint, limit int) ([]domain.Message, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	query := s.db.Where("session_id = ?", sessionID)
	if afterID > 0 {
		query = query.Where("id > ?", afterID)
	}
	var items []domain.Message
	if err := query.Order("id ASC").Limit(limit).Find(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}
