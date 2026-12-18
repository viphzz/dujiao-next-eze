package application

import (
	"errors"
	"strings"
	"testing"
	"time"

	settingsmessaging "github.com/dujiao-next/internal/modules/settings/schema/messaging"
	"github.com/dujiao-next/internal/modules/support/contract"
	"github.com/dujiao-next/internal/modules/support/domain"
)

type memorySupportRepo struct {
	nextSessionID uint
	nextMsgID     uint
	sessions      map[uint]*domain.Session
	messages      []domain.Message
}

func newMemorySupportRepo() *memorySupportRepo {
	return &memorySupportRepo{
		nextSessionID: 1,
		nextMsgID:     1,
		sessions:      map[uint]*domain.Session{},
	}
}

func (m *memorySupportRepo) CreateSession(session *domain.Session) error {
	session.ID = m.nextSessionID
	m.nextSessionID++
	if session.CreatedAt.IsZero() {
		session.CreatedAt = time.Now()
	}
	if session.UpdatedAt.IsZero() {
		session.UpdatedAt = session.CreatedAt
	}
	cp := *session
	m.sessions[cp.ID] = &cp
	return nil
}

func (m *memorySupportRepo) GetBySessionKey(sessionKey string) (*domain.Session, error) {
	for _, s := range m.sessions {
		if s.SessionKey == sessionKey {
			cp := *s
			return &cp, nil
		}
	}
	return nil, nil
}

func (m *memorySupportRepo) GetByID(id uint) (*domain.Session, error) {
	s := m.sessions[id]
	if s == nil {
		return nil, nil
	}
	cp := *s
	return &cp, nil
}

func (m *memorySupportRepo) UpdateSession(session *domain.Session) error {
	cp := *session
	m.sessions[cp.ID] = &cp
	return nil
}

func (m *memorySupportRepo) CountByStatus(status string) (int64, error) {
	var c int64
	for _, s := range m.sessions {
		if s.Status == status {
			c++
		}
	}
	return c, nil
}

func (m *memorySupportRepo) CountQueueAhead(sessionID uint) (int64, error) {
	var c int64
	for _, s := range m.sessions {
		if s.Status == domain.SessionStatusQueued && s.ID <= sessionID {
			c++
		}
	}
	return c, nil
}

func (m *memorySupportRepo) HasOpenSessionByIPHash(ipHash string) (bool, error) {
	if ipHash == "" {
		return false, nil
	}
	for _, s := range m.sessions {
		if s.ClientIPHash == ipHash && s.IsOpen() {
			return true, nil
		}
	}
	return false, nil
}

func (m *memorySupportRepo) ListOldestQueued(limit int) ([]domain.Session, error) {
	var out []domain.Session
	for id := uint(1); id < m.nextSessionID; id++ {
		if s := m.sessions[id]; s != nil && s.Status == domain.SessionStatusQueued {
			out = append(out, *s)
			if len(out) >= limit {
				break
			}
		}
	}
	return out, nil
}

func (m *memorySupportRepo) ListOpenSessions() ([]domain.Session, error) {
	var out []domain.Session
	for id := uint(1); id < m.nextSessionID; id++ {
		if s := m.sessions[id]; s != nil && s.IsOpen() {
			out = append(out, *s)
		}
	}
	return out, nil
}

func (m *memorySupportRepo) ListSessionsAdmin(contract.SessionListFilter) ([]domain.Session, int64, error) {
	var out []domain.Session
	for _, s := range m.sessions {
		out = append(out, *s)
	}
	return out, int64(len(out)), nil
}

func (m *memorySupportRepo) CountTotalUnreadForAdmin() (int64, error) {
	var total int64
	for _, s := range m.sessions {
		total += int64(s.UnreadForAdmin)
	}
	return total, nil
}

func (m *memorySupportRepo) CreateMessage(msg *domain.Message) error {
	msg.ID = m.nextMsgID
	m.nextMsgID++
	if msg.CreatedAt.IsZero() {
		msg.CreatedAt = time.Now()
	}
	m.messages = append(m.messages, *msg)
	return nil
}

func (m *memorySupportRepo) ListMessagesAfter(sessionID uint, afterID uint, limit int) ([]domain.Message, error) {
	var out []domain.Message
	for _, msg := range m.messages {
		if msg.SessionID == sessionID && msg.ID > afterID {
			out = append(out, msg)
			if len(out) >= limit {
				break
			}
		}
	}
	return out, nil
}

type stubSupportSettings struct {
	cfg settingsmessaging.SupportConfig
}

func (s *stubSupportSettings) GetSupportConfig() (settingsmessaging.SupportConfig, error) {
	return s.cfg, nil
}

func (s *stubSupportSettings) UpdateSupportConfig(cfg settingsmessaging.SupportConfig) (settingsmessaging.SupportConfig, error) {
	s.cfg = settingsmessaging.NormalizeSupportConfig(cfg)
	return s.cfg, nil
}

type stubSupportNotifier struct {
	sent []contract.NotificationPayload
}

func (n *stubSupportNotifier) NotifySupportMessage(input contract.NotificationPayload) error {
	n.sent = append(n.sent, input)
	return nil
}

func TestSupportScheduleRestWindowAndManualForceOnline(t *testing.T) {
	bj := time.FixedZone("CST", 8*3600)
	insideRest := time.Date(2026, 12, 10, 2, 30, 0, 0, bj)
	outsideRest := time.Date(2026, 12, 10, 14, 0, 0, 0, bj)

	settings := &stubSupportSettings{
		cfg: settingsmessaging.SupportConfig{
			Enabled:               true,
			OnlineMode:            settingsmessaging.SupportOnlineModeSchedule,
			RestStartTime:         "00:00",
			RestEndTime:           "09:00",
			EstimatedReplyMinutes: 5,
			MaxConcurrentSessions: 2,
			NoReplyTimeoutMinutes: 10,
		},
	}
	svc := NewService(newMemorySupportRepo(), settings, nil, "test-salt")

	// 休息时段内（排班模式）→ 不可建会话
	svc.nowFn = func() time.Time { return insideRest }
	st := svc.EvaluateOnlineStatus()
	if st.Online || !st.InRestWindow {
		t.Fatalf("expected offline during rest window, got %+v", st)
	}
	if _, err := svc.CreateVisitorSession("1.1.1.1", "hi"); !errors.Is(err, contract.ErrSupportOffline) {
		t.Fatalf("expected ErrSupportOffline, got %v", err)
	}

	// 手动开启在线（force_online）→ 即使在休息时间也能发起咨询
	settings.cfg.OnlineMode = settingsmessaging.SupportOnlineModeForceOnline
	st = svc.EvaluateOnlineStatus()
	if !st.Online || st.InRestWindow {
		t.Fatalf("expected force_online to override rest window, got %+v", st)
	}
	dto, err := svc.CreateVisitorSession("1.1.1.1", "hello")
	if err != nil || dto.Status != domain.SessionStatusActive {
		t.Fatalf("expected active session in force_online mode, got dto=%+v err=%v", dto, err)
	}

	// 跨午夜休息时段 23:00 - 09:00
	settings.cfg.OnlineMode = settingsmessaging.SupportOnlineModeSchedule
	settings.cfg.RestStartTime = "23:00"
	settings.cfg.RestEndTime = "09:00"
	svc.nowFn = func() time.Time { return outsideRest }
	if !svc.EvaluateOnlineStatus().Online {
		t.Fatal("expected online at 14:00 CST for 23:00-09:00 rest window")
	}
	lateNight := time.Date(2026, 12, 10, 23, 30, 0, 0, bj)
	svc.nowFn = func() time.Time { return lateNight }
	if svc.EvaluateOnlineStatus().Online {
		t.Fatal("expected offline at 23:30 CST for 23:00-09:00 rest window")
	}
}

func TestSupportQueueTimeoutAndSecurityGuards(t *testing.T) {
	baseNow := time.Date(2026, 12, 10, 12, 0, 0, 0, time.FixedZone("CST", 8*3600))
	curNow := baseNow
	settings := &stubSupportSettings{
		cfg: settingsmessaging.SupportConfig{
			Enabled:               true,
			OnlineMode:            settingsmessaging.SupportOnlineModeForceOnline,
			EstimatedReplyMinutes: 3,
			MaxConcurrentSessions: 1,
			NoReplyTimeoutMinutes: 5,
		},
	}
	repo := newMemorySupportRepo()
	notifier := &stubSupportNotifier{}
	svc := NewService(repo, settings, notifier, "secret-salt")
	svc.nowFn = func() time.Time { return curNow }

	// 1. 同一 IP 不能重复开启多个未关闭会话
	s1, err := svc.CreateVisitorSession("10.0.0.1", "问题1")
	if err != nil || s1.Status != domain.SessionStatusActive {
		t.Fatalf("s1 failed: %v %+v", err, s1)
	}
	if _, err := svc.CreateVisitorSession("10.0.0.1", "问题2"); !errors.Is(err, contract.ErrAlreadyHasOpenSession) {
		t.Fatalf("expected ErrAlreadyHasOpenSession for duplicate IP, got %v", err)
	}
	if len(notifier.sent) != 1 {
		t.Fatalf("expected 1 feishu notification dispatched, got %d", len(notifier.sent))
	}

	// 2. 第 2 位访客超出 MaxConcurrentSessions=1 → 自动进入排队
	s2, err := svc.CreateVisitorSession("10.0.0.2", "我也问个问题")
	if err != nil || s2.Status != domain.SessionStatusQueued || s2.QueuePosition != 1 {
		t.Fatalf("expected s2 queued at pos 1, got %+v err=%v", s2, err)
	}

	// 3. 安全校验：错误 token / 错误 session_key 一律拒绝（防 IDOR）
	if _, err := svc.GetVisitorMessages(s1.SessionKey, strings.Repeat("a", 64), 0); !errors.Is(err, contract.ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized on wrong token, got %v", err)
	}
	if _, err := svc.GetVisitorMessages("../etc/passwd", s1.VisitorToken, 0); !errors.Is(err, contract.ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized on invalid key format, got %v", err)
	}

	// 4. 2 秒防刷冷却校验
	if _, _, err := svc.SendVisitorMessage(s1.SessionKey, s1.VisitorToken, "连发"); !errors.Is(err, contract.ErrRateLimited) {
		t.Fatalf("expected ErrRateLimited within 2s, got %v", err)
	}

	// 5. 客服未回复前不会因超时误杀；客服回复后，客户超过 5 分钟未回复才会自动终止，并把 s2 从队列晋升
	curNow = baseNow.Add(3 * time.Minute)
	if _, _, err := svc.SendVisitorMessage(s2.SessionKey, s2.VisitorToken, "还在等"); err != nil {
		t.Fatalf("s2 keepalive failed: %v", err)
	}

	curNow = baseNow.Add(6 * time.Minute)
	view1BeforeAdminReply, err := svc.GetVisitorMessages(s1.SessionKey, s1.VisitorToken, 0)
	if err != nil {
		t.Fatalf("GetVisitorMessages s1 before admin reply failed: %v", err)
	}
	if view1BeforeAdminReply.Status != domain.SessionStatusActive {
		t.Fatalf("expected s1 to stay active while waiting for admin reply, got %s", view1BeforeAdminReply.Status)
	}

	adminSessions, _, err := svc.AdminListSessions(contract.SessionListFilter{Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("AdminListSessions failed: %v", err)
	}
	var s1ID uint
	for _, item := range adminSessions {
		if item.SessionKey == s1.SessionKey {
			s1ID = item.ID
			break
		}
	}
	if s1ID == 0 {
		t.Fatal("failed to find s1 numeric ID")
	}
	if _, _, err := svc.AdminReplySession(s1ID, "您好，请问有什么可以帮您？"); err != nil {
		t.Fatalf("AdminReplySession s1 failed: %v", err)
	}
	if _, _, err := svc.SendVisitorMessage(s2.SessionKey, s2.VisitorToken, "还在等2"); err != nil {
		t.Fatalf("s2 keepalive at 6m failed: %v", err)
	}
	// 推进到 9 分钟让 s2 再保活一次，再到 12 分钟使 s1 超过 5 分钟未回复而 s2 仅过 3 分钟
	curNow = baseNow.Add(9 * time.Minute)
	if _, _, err := svc.SendVisitorMessage(s2.SessionKey, s2.VisitorToken, "继续等"); err != nil {
		t.Fatalf("s2 keepalive 2 failed: %v", err)
	}
	curNow = baseNow.Add(12 * time.Minute)
	view2, err := svc.GetVisitorMessages(s2.SessionKey, s2.VisitorToken, 0)
	if err != nil {
		t.Fatalf("GetVisitorMessages s2 failed: %v", err)
	}
	if view2.Status != domain.SessionStatusActive {
		t.Fatalf("expected s2 promoted to active after s1 timeout, got %s", view2.Status)
	}
	view1, err := svc.GetVisitorMessages(s1.SessionKey, s1.VisitorToken, 0)
	if err != nil {
		t.Fatalf("GetVisitorMessages s1 failed: %v", err)
	}
	if view1.Status != domain.SessionStatusTerminated || view1.CloseReason != domain.CloseReasonTimeout {
		t.Fatalf("expected s1 terminated by timeout, got status=%s reason=%s", view1.Status, view1.CloseReason)
	}
}
