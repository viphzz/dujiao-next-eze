package contract

import (
	"errors"

	settingsmessaging "github.com/dujiao-next/internal/modules/settings/schema/messaging"
	"github.com/dujiao-next/internal/modules/support/domain"
)

var (
	ErrSupportOffline        = errors.New("support offline")
	ErrQueueFull             = errors.New("support queue full")
	ErrSessionNotFound       = errors.New("support session not found")
	ErrSessionClosed         = errors.New("support session closed")
	ErrUnauthorized          = errors.New("support unauthorized")
	ErrRateLimited           = errors.New("support rate limited")
	ErrMessageInvalid        = errors.New("support message invalid")
	ErrAlreadyHasOpenSession = errors.New("support already has open session")
	ErrMessageLimitReached   = errors.New("support message limit reached")
)

// SessionListFilter 定义后台分页查询会话列表的筛选条件。
type SessionListFilter struct {
	Status   string
	Search   string
	Page     int
	PageSize int
}

// Repository 定义客服会话与消息的持久化端口。
type Repository interface {
	CreateSession(session *domain.Session) error
	GetBySessionKey(sessionKey string) (*domain.Session, error)
	GetByID(id uint) (*domain.Session, error)
	UpdateSession(session *domain.Session) error
	CountByStatus(status string) (int64, error)
	CountQueueAhead(sessionID uint) (int64, error)
	HasOpenSessionByIPHash(ipHash string) (bool, error)
	ListOldestQueued(limit int) ([]domain.Session, error)
	ListOpenSessions() ([]domain.Session, error)
	ListSessionsAdmin(filter SessionListFilter) ([]domain.Session, int64, error)
	CountTotalUnreadForAdmin() (int64, error)

	CreateMessage(msg *domain.Message) error
	ListMessagesAfter(sessionID uint, afterID uint, limit int) ([]domain.Message, error)
}

// SettingsReader 提供客服配置读写端口。
type SettingsReader interface {
	GetSupportConfig() (settingsmessaging.SupportConfig, error)
	UpdateSupportConfig(cfg settingsmessaging.SupportConfig) (settingsmessaging.SupportConfig, error)
}

// NotificationPayload 描述推送给通知中心的新访客消息事件。
type NotificationPayload struct {
	SessionID      uint
	VisitorLabel   string
	SessionStatus  string
	MessagePreview string
}

// Notifier 触发新咨询消息通知（进入通知中心队列，支持飞书/Telegram/邮件）。
type Notifier interface {
	NotifySupportMessage(input NotificationPayload) error
}
