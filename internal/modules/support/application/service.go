package application

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	settingsmessaging "github.com/dujiao-next/internal/modules/settings/schema/messaging"
	"github.com/dujiao-next/internal/modules/support/contract"
	"github.com/dujiao-next/internal/modules/support/domain"
)

const (
	supportMaxQueueSize         = 100
	supportMaxVisitorMessages   = 50
	supportVisitorMaxRunes      = 500
	supportAdminReplyMaxRunes   = 1000
	supportMsgMinInterval       = 2 * time.Second
	supportFeishuNotifyCooldown = 60 * time.Second
	supportSweepMinInterval     = 5 * time.Second
)

var sessionKeyPattern = regexp.MustCompile(`^[a-f0-9]{32}$`)

// OnlineStatus 描述给前台/后台展示的当前客服在线与排班状态。
type OnlineStatus struct {
	Enabled               bool   `json:"enabled"`
	Online                bool   `json:"online"`
	OnlineMode            string `json:"online_mode"`
	InRestWindow          bool   `json:"in_rest_window"`
	RestStartTime         string `json:"rest_start_time"`
	RestEndTime           string `json:"rest_end_time"`
	EstimatedReplyMinutes int    `json:"estimated_reply_minutes"`
	MaxConcurrentSessions int    `json:"max_concurrent_sessions"`
	NoReplyTimeoutMinutes int    `json:"no_reply_timeout_minutes"`
	ActiveCount           int64  `json:"active_count"`
	QueuedCount           int64  `json:"queued_count"`
	WillQueue             bool   `json:"will_queue"`
	WelcomeMessage        string `json:"welcome_message"`
}

// PublicMessageDTO 脱敏后的访客可见消息。
type PublicMessageDTO struct {
	ID         uint      `json:"id"`
	SenderRole string    `json:"sender_role"`
	Content    string    `json:"content"`
	CreatedAt  time.Time `json:"created_at"`
}

// PublicSessionDTO 脱敏后的访客会话信息（不包含数据库自增 ID、TokenHash、IPHash）。
type PublicSessionDTO struct {
	SessionKey            string             `json:"session_key"`
	VisitorToken          string             `json:"visitor_token,omitempty"`
	VisitorLabel          string             `json:"visitor_label"`
	Status                string             `json:"status"`
	CloseReason           string             `json:"close_reason"`
	QueuePosition         int64              `json:"queue_position"`
	EstimatedReplyMinutes int                `json:"estimated_reply_minutes"`
	NoReplyTimeoutMinutes int                `json:"no_reply_timeout_minutes"`
	CreatedAt             time.Time          `json:"created_at"`
	UpdatedAt             time.Time          `json:"updated_at"`
	Messages              []PublicMessageDTO `json:"messages,omitempty"`
}

// Service 承载高安全在线客服核心用例。
type Service struct {
	repo     contract.Repository
	settings contract.SettingsReader
	notifier contract.Notifier
	salt     string

	nowFn     func() time.Time
	sweepMu   sync.Mutex
	lastSweep time.Time
}

// NewService 创建在线客服服务实例。
func NewService(repo contract.Repository, settings contract.SettingsReader, notifier contract.Notifier, secretSalt string) *Service {
	return &Service{
		repo:     repo,
		settings: settings,
		notifier: notifier,
		salt:     strings.TrimSpace(secretSalt),
		nowFn:    time.Now,
	}
}

func (s *Service) now() time.Time {
	if s != nil && s.nowFn != nil {
		return s.nowFn()
	}
	return time.Now()
}

func (s *Service) loadConfig() settingsmessaging.SupportConfig {
	if s == nil || s.settings == nil {
		return settingsmessaging.DefaultSupportConfig()
	}
	cfg, err := s.settings.GetSupportConfig()
	if err != nil {
		return settingsmessaging.DefaultSupportConfig()
	}
	return settingsmessaging.NormalizeSupportConfig(cfg)
}

// GetConfig 返回当前客服配置。
func (s *Service) GetConfig() (settingsmessaging.SupportConfig, error) {
	if s == nil || s.settings == nil {
		return settingsmessaging.DefaultSupportConfig(), nil
	}
	return s.settings.GetSupportConfig()
}

// UpdateConfig 更新客服配置。
func (s *Service) UpdateConfig(cfg settingsmessaging.SupportConfig) (settingsmessaging.SupportConfig, error) {
	if s == nil || s.settings == nil {
		return settingsmessaging.SupportConfig{}, contract.ErrUnauthorized
	}
	updated, err := s.settings.UpdateSupportConfig(cfg)
	if err != nil {
		return settingsmessaging.SupportConfig{}, err
	}
	s.forceSweep(updated)
	return updated, nil
}

// EvaluateOnlineStatus 计算当前客服是否在线、是否处于休息时间以及排队人数。
func (s *Service) EvaluateOnlineStatus() OnlineStatus {
	cfg := s.loadConfig()
	s.maybeSweep(cfg)

	now := s.now()
	online, inRest := computeOnlineState(cfg, now)
	activeCount, _ := s.repo.CountByStatus(domain.SessionStatusActive)
	queuedCount, _ := s.repo.CountByStatus(domain.SessionStatusQueued)

	return OnlineStatus{
		Enabled:               cfg.Enabled,
		Online:                online,
		OnlineMode:            cfg.OnlineMode,
		InRestWindow:          inRest,
		RestStartTime:         cfg.RestStartTime,
		RestEndTime:           cfg.RestEndTime,
		EstimatedReplyMinutes: cfg.EstimatedReplyMinutes,
		MaxConcurrentSessions: cfg.MaxConcurrentSessions,
		NoReplyTimeoutMinutes: cfg.NoReplyTimeoutMinutes,
		ActiveCount:           activeCount,
		QueuedCount:           queuedCount,
		WillQueue:             online && activeCount >= int64(cfg.MaxConcurrentSessions),
		WelcomeMessage:        cfg.WelcomeMessage,
	}
}

func computeOnlineState(cfg settingsmessaging.SupportConfig, now time.Time) (online bool, inRest bool) {
	if !cfg.Enabled {
		return false, false
	}
	switch cfg.OnlineMode {
	case settingsmessaging.SupportOnlineModeForceOnline:
		return true, false
	case settingsmessaging.SupportOnlineModeForceOffline:
		return false, true
	default:
		inRest = cfg.IsInRestWindow(now)
		return !inRest, inRest
	}
}

// CreateVisitorSession 为前台访客创建受高强度随机 Token 保护的客服会话。
func (s *Service) CreateVisitorSession(clientIP string, initialMessage string) (*PublicSessionDTO, error) {
	cfg := s.loadConfig()
	s.forceSweep(cfg)

	now := s.now()
	online, _ := computeOnlineState(cfg, now)
	if !online {
		return nil, contract.ErrSupportOffline
	}

	cleanedInitial := sanitizePlainText(initialMessage, supportVisitorMaxRunes)
	if strings.TrimSpace(initialMessage) != "" && cleanedInitial == "" {
		return nil, contract.ErrMessageInvalid
	}

	ipHash := s.hashClientIP(clientIP)
	if ipHash != "" {
		hasOpen, err := s.repo.HasOpenSessionByIPHash(ipHash)
		if err != nil {
			return nil, err
		}
		if hasOpen {
			return nil, contract.ErrAlreadyHasOpenSession
		}
	}

	activeCount, err := s.repo.CountByStatus(domain.SessionStatusActive)
	if err != nil {
		return nil, err
	}
	queuedCount, err := s.repo.CountByStatus(domain.SessionStatusQueued)
	if err != nil {
		return nil, err
	}

	status := domain.SessionStatusActive
	if activeCount >= int64(cfg.MaxConcurrentSessions) {
		if queuedCount >= supportMaxQueueSize {
			return nil, contract.ErrQueueFull
		}
		status = domain.SessionStatusQueued
	}

	sessionKey, err := randomHex(16)
	if err != nil {
		return nil, err
	}
	visitorToken, err := randomHex(32)
	if err != nil {
		return nil, err
	}
	visitorLabel := fmt.Sprintf("访客 #%s", strings.ToUpper(sessionKey[:6]))

	session := &domain.Session{
		SessionKey:   sessionKey,
		TokenHash:    sha256Hex(visitorToken),
		VisitorLabel: visitorLabel,
		ClientIPHash: ipHash,
		Status:       status,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if cleanedInitial != "" {
		session.LastVisitorMsgAt = &now
		session.LastFeishuNotifyAt = &now
		session.UnreadForAdmin = 1
		session.MessageCount = 1
	}

	if err := s.repo.CreateSession(session); err != nil {
		return nil, err
	}

	var queuePos int64
	if status == domain.SessionStatusQueued {
		queuePos, _ = s.repo.CountQueueAhead(session.ID)
		if queuePos < 1 {
			queuePos = 1
		}
	}

	var msgs []domain.Message
	welcomeMsg := &domain.Message{
		SessionID:  session.ID,
		SenderRole: domain.SenderRoleSystem,
		Content:    buildSystemGreeting(cfg, status, queuePos),
	}
	if err := s.repo.CreateMessage(welcomeMsg); err == nil {
		msgs = append(msgs, *welcomeMsg)
	}

	if cleanedInitial != "" {
		vMsg := &domain.Message{
			SessionID:  session.ID,
			SenderRole: domain.SenderRoleVisitor,
			Content:    cleanedInitial,
		}
		if err := s.repo.CreateMessage(vMsg); err == nil {
			msgs = append(msgs, *vMsg)
		}
		s.dispatchNotification(session, queuePos, cleanedInitial)
	}

	return toPublicSessionDTO(session, visitorToken, queuePos, cfg, msgs), nil
}

// GetVisitorMessages 校验会话令牌并返回指定 ID 之后的新增消息。
func (s *Service) GetVisitorMessages(sessionKey, visitorToken string, afterID uint) (*PublicSessionDTO, error) {
	session, err := s.authenticateVisitor(sessionKey, visitorToken)
	if err != nil {
		return nil, err
	}
	cfg := s.loadConfig()
	s.maybeSweep(cfg)

	// sweep 可能已晋升或终止会话，重新读取最新状态
	refreshed, err := s.repo.GetByID(session.ID)
	if err != nil || refreshed == nil {
		return nil, contract.ErrSessionNotFound
	}
	var queuePos int64
	if refreshed.Status == domain.SessionStatusQueued {
		queuePos, _ = s.repo.CountQueueAhead(refreshed.ID)
	}
	msgs, err := s.repo.ListMessagesAfter(refreshed.ID, afterID, 100)
	if err != nil {
		return nil, err
	}
	return toPublicSessionDTO(refreshed, "", queuePos, cfg, msgs), nil
}

// SendVisitorMessage 校验令牌、防刷间隔与消息长度后写入访客消息，并在冷却允许时异步触发飞书通知。
func (s *Service) SendVisitorMessage(sessionKey, visitorToken, rawContent string) (*PublicSessionDTO, *PublicMessageDTO, error) {
	session, err := s.authenticateVisitor(sessionKey, visitorToken)
	if err != nil {
		return nil, nil, err
	}
	cfg := s.loadConfig()
	s.forceSweep(cfg)

	refreshed, err := s.repo.GetByID(session.ID)
	if err != nil || refreshed == nil {
		return nil, nil, contract.ErrSessionNotFound
	}
	if !refreshed.IsOpen() {
		return nil, nil, contract.ErrSessionClosed
	}

	now := s.now()
	if refreshed.MessageCount >= supportMaxVisitorMessages {
		return nil, nil, contract.ErrMessageLimitReached
	}
	if refreshed.LastVisitorMsgAt != nil && now.Sub(*refreshed.LastVisitorMsgAt) < supportMsgMinInterval {
		return nil, nil, contract.ErrRateLimited
	}

	cleaned := sanitizePlainText(rawContent, supportVisitorMaxRunes)
	if cleaned == "" {
		return nil, nil, contract.ErrMessageInvalid
	}

	msg := &domain.Message{
		SessionID:  refreshed.ID,
		SenderRole: domain.SenderRoleVisitor,
		Content:    cleaned,
	}
	if err := s.repo.CreateMessage(msg); err != nil {
		return nil, nil, err
	}

	shouldNotify := refreshed.LastFeishuNotifyAt == nil || now.Sub(*refreshed.LastFeishuNotifyAt) >= supportFeishuNotifyCooldown
	if shouldNotify {
		refreshed.LastFeishuNotifyAt = &now
	}
	refreshed.LastVisitorMsgAt = &now
	refreshed.UnreadForAdmin++
	refreshed.MessageCount++
	if err := s.repo.UpdateSession(refreshed); err != nil {
		return nil, nil, err
	}

	var queuePos int64
	if refreshed.Status == domain.SessionStatusQueued {
		queuePos, _ = s.repo.CountQueueAhead(refreshed.ID)
	}
	if shouldNotify {
		s.dispatchNotification(refreshed, queuePos, cleaned)
	}

	pubMsg := toPublicMessageDTO(*msg)
	return toPublicSessionDTO(refreshed, "", queuePos, cfg, nil), &pubMsg, nil
}

// CloseVisitorSession 由访客主动结束当前会话，并触发排队队列晋升。
func (s *Service) CloseVisitorSession(sessionKey, visitorToken string) error {
	session, err := s.authenticateVisitor(sessionKey, visitorToken)
	if err != nil {
		return err
	}
	if !session.IsOpen() {
		return nil
	}
	session.Status = domain.SessionStatusClosed
	session.CloseReason = domain.CloseReasonVisitorClosed
	session.UnreadForAdmin = 0
	if err := s.repo.UpdateSession(session); err != nil {
		return err
	}
	_ = s.repo.CreateMessage(&domain.Message{
		SessionID:  session.ID,
		SenderRole: domain.SenderRoleSystem,
		Content:    "访客已结束本次咨询。",
	})
	s.forceSweep(s.loadConfig())
	return nil
}

// AdminListSessions 查询后台会话列表（含自动超时终止与排队晋升）。
func (s *Service) AdminListSessions(filter contract.SessionListFilter) ([]domain.Session, int64, error) {
	s.maybeSweep(s.loadConfig())
	return s.repo.ListSessionsAdmin(filter)
}

// AdminCountUnread 统计后台未读客服消息总数。
func (s *Service) AdminCountUnread() (int64, error) {
	s.maybeSweep(s.loadConfig())
	return s.repo.CountTotalUnreadForAdmin()
}

// AdminGetSessionMessages 管理员查看会话详情与消息列表，同时清零该会话未读计数。
func (s *Service) AdminGetSessionMessages(sessionID uint, afterID uint) (*domain.Session, []domain.Message, error) {
	s.maybeSweep(s.loadConfig())
	session, err := s.repo.GetByID(sessionID)
	if err != nil {
		return nil, nil, err
	}
	if session == nil {
		return nil, nil, contract.ErrSessionNotFound
	}
	if session.UnreadForAdmin > 0 {
		session.UnreadForAdmin = 0
		_ = s.repo.UpdateSession(session)
	}
	msgs, err := s.repo.ListMessagesAfter(session.ID, afterID, 200)
	if err != nil {
		return nil, nil, err
	}
	return session, msgs, nil
}

// AdminReplySession 管理员回复访客（若会话仍在排队中则自动转为进行中）。
func (s *Service) AdminReplySession(sessionID uint, rawContent string) (*domain.Session, *domain.Message, error) {
	session, err := s.repo.GetByID(sessionID)
	if err != nil {
		return nil, nil, err
	}
	if session == nil {
		return nil, nil, contract.ErrSessionNotFound
	}
	if !session.IsOpen() {
		return nil, nil, contract.ErrSessionClosed
	}
	cleaned := sanitizePlainText(rawContent, supportAdminReplyMaxRunes)
	if cleaned == "" {
		return nil, nil, contract.ErrMessageInvalid
	}

	now := s.now()
	if session.Status == domain.SessionStatusQueued {
		session.Status = domain.SessionStatusActive
	}
	session.LastAdminMsgAt = &now
	session.UnreadForAdmin = 0
	if err := s.repo.UpdateSession(session); err != nil {
		return nil, nil, err
	}

	msg := &domain.Message{
		SessionID:  session.ID,
		SenderRole: domain.SenderRoleAdmin,
		Content:    cleaned,
	}
	if err := s.repo.CreateMessage(msg); err != nil {
		return nil, nil, err
	}
	return session, msg, nil
}

// AdminAcceptSession 管理员手动提前接入排队中的会话。
func (s *Service) AdminAcceptSession(sessionID uint) (*domain.Session, error) {
	session, err := s.repo.GetByID(sessionID)
	if err != nil {
		return nil, err
	}
	if session == nil {
		return nil, contract.ErrSessionNotFound
	}
	if session.Status != domain.SessionStatusQueued {
		return session, nil
	}
	cfg := s.loadConfig()
	session.Status = domain.SessionStatusActive
	if err := s.repo.UpdateSession(session); err != nil {
		return nil, err
	}
	_ = s.repo.CreateMessage(&domain.Message{
		SessionID:  session.ID,
		SenderRole: domain.SenderRoleSystem,
		Content:    fmt.Sprintf("已为您接入在线客服，预计 %d 分钟以内进行回复。", cfg.EstimatedReplyMinutes),
	})
	return session, nil
}

// AdminCloseSession 管理员关闭会话，并触发排队队列晋升。
func (s *Service) AdminCloseSession(sessionID uint) error {
	session, err := s.repo.GetByID(sessionID)
	if err != nil {
		return err
	}
	if session == nil {
		return contract.ErrSessionNotFound
	}
	if !session.IsOpen() {
		return nil
	}
	session.Status = domain.SessionStatusClosed
	session.CloseReason = domain.CloseReasonAdminClosed
	session.UnreadForAdmin = 0
	if err := s.repo.UpdateSession(session); err != nil {
		return err
	}
	_ = s.repo.CreateMessage(&domain.Message{
		SessionID:  session.ID,
		SenderRole: domain.SenderRoleSystem,
		Content:    "客服已结束本次咨询，感谢您的使用。",
	})
	s.forceSweep(s.loadConfig())
	return nil
}

func (s *Service) authenticateVisitor(sessionKey, visitorToken string) (*domain.Session, error) {
	key := strings.ToLower(strings.TrimSpace(sessionKey))
	tok := strings.TrimSpace(visitorToken)
	if !sessionKeyPattern.MatchString(key) || len(tok) < 32 {
		return nil, contract.ErrUnauthorized
	}
	session, err := s.repo.GetBySessionKey(key)
	if err != nil {
		return nil, err
	}
	if session == nil {
		return nil, contract.ErrSessionNotFound
	}
	gotHash := sha256Hex(tok)
	if len(session.TokenHash) == 0 || subtle.ConstantTimeCompare([]byte(gotHash), []byte(session.TokenHash)) != 1 {
		return nil, contract.ErrUnauthorized
	}
	return session, nil
}

func (s *Service) maybeSweep(cfg settingsmessaging.SupportConfig) {
	s.sweepMu.Lock()
	if !s.lastSweep.IsZero() && s.now().Sub(s.lastSweep) < supportSweepMinInterval {
		s.sweepMu.Unlock()
		return
	}
	s.lastSweep = s.now()
	s.sweepMu.Unlock()
	s.runSweepLocked(cfg)
}

func (s *Service) forceSweep(cfg settingsmessaging.SupportConfig) {
	s.sweepMu.Lock()
	s.lastSweep = s.now()
	s.sweepMu.Unlock()
	s.runSweepLocked(cfg)
}

func (s *Service) runSweepLocked(cfg settingsmessaging.SupportConfig) {
	if s == nil || s.repo == nil {
		return
	}
	now := s.now()
	timeoutDur := time.Duration(cfg.NoReplyTimeoutMinutes) * time.Minute
	openSessions, err := s.repo.ListOpenSessions()
	if err != nil {
		return
	}

	var activeCount int
	var queued []domain.Session
	for i := range openSessions {
		sess := &openSessions[i]
		timedOut := false
		if sess.Status == domain.SessionStatusQueued {
			lastActivity := sess.CreatedAt
			if sess.LastVisitorMsgAt != nil && sess.LastVisitorMsgAt.After(lastActivity) {
				lastActivity = *sess.LastVisitorMsgAt
			}
			if now.Sub(lastActivity) >= timeoutDur {
				timedOut = true
			}
		} else if sess.Status == domain.SessionStatusActive {
			// 仅在客服已回复后，客户超过设定时长未再回复时才自动结束会话
			if sess.LastAdminMsgAt != nil {
				visitorUnreplied := sess.LastVisitorMsgAt == nil || sess.LastAdminMsgAt.After(*sess.LastVisitorMsgAt)
				if visitorUnreplied && now.Sub(*sess.LastAdminMsgAt) >= timeoutDur {
					timedOut = true
				}
			}
		}

		if timedOut {
			sess.Status = domain.SessionStatusTerminated
			sess.CloseReason = domain.CloseReasonTimeout
			sess.UnreadForAdmin = 0
			if err := s.repo.UpdateSession(sess); err == nil {
				_ = s.repo.CreateMessage(&domain.Message{
					SessionID:  sess.ID,
					SenderRole: domain.SenderRoleSystem,
					Content:    fmt.Sprintf("您已超过 %d 分钟未回复，本次咨询已自动结束。如需帮助请重新发起咨询。", cfg.NoReplyTimeoutMinutes),
				})
			}
			continue
		}

		if sess.Status == domain.SessionStatusActive {
			activeCount++
		} else if sess.Status == domain.SessionStatusQueued {
			queued = append(queued, *sess)
		}
	}

	// 按先来先服务把排在前面的会话晋升为 active
	for i := range queued {
		if activeCount >= cfg.MaxConcurrentSessions {
			break
		}
		sess := &queued[i]
		sess.Status = domain.SessionStatusActive
		if err := s.repo.UpdateSession(sess); err == nil {
			activeCount++
			_ = s.repo.CreateMessage(&domain.Message{
				SessionID:  sess.ID,
				SenderRole: domain.SenderRoleSystem,
				Content:    fmt.Sprintf("已为您接入在线客服，预计 %d 分钟以内进行回复。", cfg.EstimatedReplyMinutes),
			})
			if sess.UnreadForAdmin > 0 {
				s.dispatchNotification(sess, 0, "（排队会话已接入等待回复）")
			}
		}
	}
}

func (s *Service) dispatchNotification(session *domain.Session, queuePos int64, preview string) {
	if s == nil || s.notifier == nil || session == nil {
		return
	}
	statusText := "咨询中"
	if session.Status == domain.SessionStatusQueued {
		if queuePos > 0 {
			statusText = fmt.Sprintf("排队中（第 %d 位）", queuePos)
		} else {
			statusText = "排队中"
		}
	}
	_ = s.notifier.NotifySupportMessage(contract.NotificationPayload{
		SessionID:      session.ID,
		VisitorLabel:   session.VisitorLabel,
		SessionStatus:  statusText,
		MessagePreview: sanitizePlainText(preview, 200),
	})
}

func (s *Service) hashClientIP(clientIP string) string {
	ip := strings.TrimSpace(clientIP)
	if ip == "" {
		return ""
	}
	return sha256Hex(s.salt + "|" + ip)
}

func buildSystemGreeting(cfg settingsmessaging.SupportConfig, status string, queuePos int64) string {
	if status == domain.SessionStatusQueued {
		if queuePos > 0 {
			return fmt.Sprintf("当前咨询人数较多，您正在排队中（第 %d 位）。预计接入后 %d 分钟以内回复。", queuePos, cfg.EstimatedReplyMinutes)
		}
		return fmt.Sprintf("当前咨询人数较多，您正在排队中。预计接入后 %d 分钟以内回复。", cfg.EstimatedReplyMinutes)
	}
	return fmt.Sprintf("%s（预计 %d 分钟以内进行回复；客服回复后，若您超过 %d 分钟未回复将自动结束会话）", cfg.WelcomeMessage, cfg.EstimatedReplyMinutes, cfg.NoReplyTimeoutMinutes)
}

func toPublicMessageDTO(msg domain.Message) PublicMessageDTO {
	return PublicMessageDTO{
		ID:         msg.ID,
		SenderRole: msg.SenderRole,
		Content:    msg.Content,
		CreatedAt:  msg.CreatedAt,
	}
}

func toPublicSessionDTO(
	session *domain.Session,
	visitorToken string,
	queuePos int64,
	cfg settingsmessaging.SupportConfig,
	msgs []domain.Message,
) *PublicSessionDTO {
	out := &PublicSessionDTO{
		SessionKey:            session.SessionKey,
		VisitorToken:          visitorToken,
		VisitorLabel:          session.VisitorLabel,
		Status:                session.Status,
		CloseReason:           session.CloseReason,
		QueuePosition:         queuePos,
		EstimatedReplyMinutes: cfg.EstimatedReplyMinutes,
		NoReplyTimeoutMinutes: cfg.NoReplyTimeoutMinutes,
		CreatedAt:             session.CreatedAt,
		UpdatedAt:             session.UpdatedAt,
	}
	if len(msgs) > 0 {
		out.Messages = make([]PublicMessageDTO, 0, len(msgs))
		for _, m := range msgs {
			out.Messages = append(out.Messages, toPublicMessageDTO(m))
		}
	}
	return out
}

func randomHex(numBytes int) (string, error) {
	buf := make([]byte, numBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func sha256Hex(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func sanitizePlainText(input string, maxRunes int) string {
	var b strings.Builder
	for _, r := range input {
		if r == '\r' || r == '\t' {
			b.WriteRune(' ')
			continue
		}
		if r == '\n' {
			b.WriteRune('\n')
			continue
		}
		if r < 0x20 || r == 0x7f {
			continue
		}
		b.WriteRune(r)
	}
	cleaned := strings.TrimSpace(b.String())
	if maxRunes > 0 && utf8.RuneCountInString(cleaned) > maxRunes {
		runes := []rune(cleaned)
		cleaned = strings.TrimSpace(string(runes[:maxRunes]))
	}
	return cleaned
}
