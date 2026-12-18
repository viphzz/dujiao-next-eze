package domain

import "time"

const (
	SessionStatusQueued     = "queued"
	SessionStatusActive     = "active"
	SessionStatusClosed     = "closed"
	SessionStatusTerminated = "terminated"

	CloseReasonTimeout       = "timeout"
	CloseReasonAdminClosed   = "admin_closed"
	CloseReasonVisitorClosed = "visitor_closed"

	SenderRoleVisitor = "visitor"
	SenderRoleAdmin   = "admin"
	SenderRoleSystem  = "system"
)

// Session 表示一次访客在线客服会话。
// TokenHash 与 ClientIPHash 均仅在后端用于鉴权与防刷校验，禁止通过公开接口序列化返回。
type Session struct {
	ID                 uint       `gorm:"primarykey" json:"id"`
	SessionKey         string     `gorm:"type:varchar(64);uniqueIndex;not null" json:"session_key"`
	TokenHash          string     `gorm:"type:varchar(64);not null" json:"-"`
	VisitorLabel       string     `gorm:"type:varchar(64);not null;default:''" json:"visitor_label"`
	ClientIPHash       string     `gorm:"type:varchar(64);index;not null;default:''" json:"-"`
	Status             string     `gorm:"type:varchar(24);index;not null;default:'active'" json:"status"`
	CloseReason        string     `gorm:"type:varchar(32);not null;default:''" json:"close_reason"`
	LastVisitorMsgAt   *time.Time `gorm:"index" json:"last_visitor_msg_at,omitempty"`
	LastAdminMsgAt     *time.Time `json:"last_admin_msg_at,omitempty"`
	LastFeishuNotifyAt *time.Time `json:"last_feishu_notify_at,omitempty"`
	UnreadForAdmin     int        `gorm:"not null;default:0;index" json:"unread_for_admin"`
	MessageCount       int        `gorm:"not null;default:0" json:"message_count"`
	CreatedAt          time.Time  `gorm:"index" json:"created_at"`
	UpdatedAt          time.Time  `gorm:"index" json:"updated_at"`
}

// TableName 指定表名
func (Session) TableName() string {
	return "support_sessions"
}

// IsOpen 返回会话是否仍处于未结束状态（排队中或进行中）。
func (s Session) IsOpen() bool {
	return s.Status == SessionStatusActive || s.Status == SessionStatusQueued
}

// Message 表示客服会话中的单条纯文本消息。
type Message struct {
	ID         uint      `gorm:"primarykey" json:"id"`
	SessionID  uint      `gorm:"index;not null" json:"session_id"`
	SenderRole string    `gorm:"type:varchar(16);not null" json:"sender_role"`
	Content    string    `gorm:"type:text;not null" json:"content"`
	CreatedAt  time.Time `gorm:"index" json:"created_at"`
}

// TableName 指定表名
func (Message) TableName() string {
	return "support_messages"
}
