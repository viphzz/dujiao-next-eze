package notificationadapter

import (
	"github.com/dujiao-next/internal/constants"
	notificationcontract "github.com/dujiao-next/internal/modules/notification/contract"
	supportcontract "github.com/dujiao-next/internal/modules/support/contract"
	"github.com/dujiao-next/internal/shared/jsonmap"
)

// Notifier 把在线客服新消息事件转发至通知中心队列（飞书 / Telegram / 邮件）。
type Notifier struct {
	enqueuer notificationcontract.NotificationEnqueuer
}

var _ supportcontract.Notifier = (*Notifier)(nil)

// New 创建客服通知适配器。
func New(enqueuer notificationcontract.NotificationEnqueuer) supportcontract.Notifier {
	if enqueuer == nil {
		return nil
	}
	return &Notifier{enqueuer: enqueuer}
}

func (n *Notifier) NotifySupportMessage(input supportcontract.NotificationPayload) error {
	return n.enqueuer.Enqueue(notificationcontract.EnqueueInput{
		EventType: constants.NotificationEventCustomerSupportMessage,
		BizType:   "support_session",
		BizID:     input.SessionID,
		Data: jsonmap.JSON{
			"visitor_label":   input.VisitorLabel,
			"session_status":  input.SessionStatus,
			"message_preview": input.MessagePreview,
		},
	})
}
