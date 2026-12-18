package domain

import "time"

const (
	FriendLinkStatusPending  = "pending"
	FriendLinkStatusApproved = "approved"
	FriendLinkStatusRejected = "rejected"

	FriendLinkSourceAdmin = "admin"
	FriendLinkSourceApply = "apply"
)

// FriendLink 友情链接领域实体。
type FriendLink struct {
	ID            uint       `gorm:"primarykey" json:"id"`
	Name          string     `gorm:"type:varchar(100);not null" json:"name"`
	URL           string     `gorm:"type:varchar(500);not null" json:"url"`
	NormalizedURL string     `gorm:"type:varchar(500);index" json:"-"`
	Logo          string     `gorm:"type:varchar(500)" json:"logo"`
	Description   string     `gorm:"type:varchar(300)" json:"description"`
	Contact       string     `gorm:"type:varchar(120)" json:"contact"`
	Status        string     `gorm:"type:varchar(20);not null;default:'pending';index" json:"status"`
	SortOrder     int        `gorm:"default:0;index" json:"sort_order"`
	Source        string     `gorm:"type:varchar(20);not null;default:'admin'" json:"source"`
	ApplicantIP   string     `gorm:"type:varchar(64)" json:"applicant_ip"`
	ReviewNote    string     `gorm:"type:varchar(300)" json:"review_note"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
	DeletedAt     *time.Time `gorm:"index" json:"-"`
}

// TableName 指定友情链接表名。
func (FriendLink) TableName() string {
	return "friend_links"
}
