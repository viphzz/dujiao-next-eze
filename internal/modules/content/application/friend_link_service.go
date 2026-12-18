package application

import (
	"context"
	"net"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/dujiao-next/internal/modules/content/contract"
	"github.com/dujiao-next/internal/modules/content/domain"
)

const (
	maxFriendLinkNameLen        = 100
	maxFriendLinkURLLen         = 500
	maxFriendLinkDescLen        = 300
	maxFriendLinkContactLen     = 120
	maxFriendLinkReviewNoteLen  = 300
	maxFriendLinkPendingPerIP   = 5
	maxFriendLinkPendingTotal   = 200
	defaultApplyFriendLinkOrder = 100
)

// ApplyFriendLinkInput 描述前台用户提交友链申请的输入。
type ApplyFriendLinkInput struct {
	Name        string
	URL         string
	Description string
	Contact     string
	WebsiteHP   string
	ApplicantIP string
}

// AdminFriendLinkInput 描述后台创建或更新友链的输入。
type AdminFriendLinkInput struct {
	Name        string
	URL         string
	Description string
	Contact     string
	Status      string
	SortOrder   int
	ReviewNote  string
}

// FriendLinkService 处理友情链接用例。
type FriendLinkService struct {
	store       contract.FriendLinkStore
	configStore contract.FriendLinkConfigStore
}

// NewFriendLinkService 创建友情链接服务。
func NewFriendLinkService(store contract.FriendLinkStore) *FriendLinkService {
	return &FriendLinkService{store: store}
}

// WithConfigStore 注入友情链接开关配置存储。
func (s *FriendLinkService) WithConfigStore(configStore contract.FriendLinkConfigStore) *FriendLinkService {
	s.configStore = configStore
	return s
}

// IsApplyEnabled 查询是否开放前台自助申请友链（未配置时默认开放）。
func (s *FriendLinkService) IsApplyEnabled(ctx context.Context) (bool, error) {
	if s.configStore == nil {
		return true, nil
	}
	return s.configStore.IsApplyEnabled(ctx)
}

// SetApplyEnabled 更新是否开放前台自助申请友链。
func (s *FriendLinkService) SetApplyEnabled(ctx context.Context, enabled bool) error {
	if s.configStore == nil {
		return nil
	}
	return s.configStore.SetApplyEnabled(ctx, enabled)
}

// ListPublic 获取前台展示的已通过友链。
func (s *FriendLinkService) ListPublic(ctx context.Context) ([]domain.FriendLink, error) {
	return s.store.ListApproved(ctx)
}

// Apply 处理前台用户自助提交的友链申请（强制进入 pending 审核队列）。
func (s *FriendLinkService) Apply(ctx context.Context, input ApplyFriendLinkInput) (*domain.FriendLink, error) {
	enabled, err := s.IsApplyEnabled(ctx)
	if err != nil {
		return nil, err
	}
	if !enabled {
		return nil, contract.ErrFriendLinkApplyDisabled
	}

	if strings.TrimSpace(input.WebsiteHP) != "" {
		return nil, contract.ErrFriendLinkInvalid
	}

	name, description, contact, err := validateFriendLinkTexts(input.Name, input.Description, input.Contact)
	if err != nil {
		return nil, err
	}
	rawURL, normalizedURL, err := validateAndNormalizeURL(input.URL)
	if err != nil {
		return nil, err
	}

	dupCount, err := s.store.CountByNormalizedURL(
		ctx,
		normalizedURL,
		[]string{domain.FriendLinkStatusPending, domain.FriendLinkStatusApproved},
		nil,
	)
	if err != nil {
		return nil, err
	}
	if dupCount > 0 {
		return nil, contract.ErrFriendLinkURLExists
	}

	totalPending, err := s.store.CountByStatus(ctx, domain.FriendLinkStatusPending)
	if err != nil {
		return nil, err
	}
	if totalPending >= maxFriendLinkPendingTotal {
		return nil, contract.ErrFriendLinkRateLimited
	}

	ip := strings.TrimSpace(input.ApplicantIP)
	if ip != "" {
		ipPending, err := s.store.CountPendingByIP(ctx, ip)
		if err != nil {
			return nil, err
		}
		if ipPending >= maxFriendLinkPendingPerIP {
			return nil, contract.ErrFriendLinkRateLimited
		}
	}

	link := &domain.FriendLink{
		Name:          name,
		URL:           rawURL,
		NormalizedURL: normalizedURL,
		Logo:          "",
		Description:   description,
		Contact:       contact,
		Status:        domain.FriendLinkStatusPending,
		SortOrder:     defaultApplyFriendLinkOrder,
		Source:        domain.FriendLinkSourceApply,
		ApplicantIP:   ip,
	}
	if err := s.store.Create(ctx, link); err != nil {
		return nil, err
	}
	return link, nil
}

// ListAdmin 获取后台友链分页列表及待审核计数。
func (s *FriendLinkService) ListAdmin(ctx context.Context, query contract.FriendLinkQuery) ([]domain.FriendLink, int64, int64, error) {
	status := strings.TrimSpace(query.Status)
	if status != "" && !isValidFriendLinkStatus(status) {
		return nil, 0, 0, contract.ErrFriendLinkStatusInvalid
	}
	query.Status = status

	links, total, err := s.store.List(ctx, query)
	if err != nil {
		return nil, 0, 0, err
	}
	pendingCount, err := s.store.CountByStatus(ctx, domain.FriendLinkStatusPending)
	if err != nil {
		return nil, 0, 0, err
	}
	return links, total, pendingCount, nil
}

// CreateAdmin 后台新增友链（默认直接通过）。
func (s *FriendLinkService) CreateAdmin(ctx context.Context, input AdminFriendLinkInput) (*domain.FriendLink, error) {
	name, description, contact, err := validateFriendLinkTexts(input.Name, input.Description, input.Contact)
	if err != nil {
		return nil, err
	}
	rawURL, normalizedURL, err := validateAndNormalizeURL(input.URL)
	if err != nil {
		return nil, err
	}
	status := strings.TrimSpace(input.Status)
	if status == "" {
		status = domain.FriendLinkStatusApproved
	}
	if !isValidFriendLinkStatus(status) {
		return nil, contract.ErrFriendLinkStatusInvalid
	}
	reviewNote, err := cleanOptionalText(input.ReviewNote, maxFriendLinkReviewNoteLen)
	if err != nil {
		return nil, err
	}

	dupCount, err := s.store.CountByNormalizedURL(
		ctx,
		normalizedURL,
		[]string{domain.FriendLinkStatusPending, domain.FriendLinkStatusApproved},
		nil,
	)
	if err != nil {
		return nil, err
	}
	if dupCount > 0 {
		return nil, contract.ErrFriendLinkURLExists
	}

	link := &domain.FriendLink{
		Name:          name,
		URL:           rawURL,
		NormalizedURL: normalizedURL,
		Logo:          "",
		Description:   description,
		Contact:       contact,
		Status:        status,
		SortOrder:     input.SortOrder,
		Source:        domain.FriendLinkSourceAdmin,
		ReviewNote:    reviewNote,
	}
	if err := s.store.Create(ctx, link); err != nil {
		return nil, err
	}
	return link, nil
}

// UpdateAdmin 后台更新友链详情。
func (s *FriendLinkService) UpdateAdmin(ctx context.Context, id uint, input AdminFriendLinkInput) (*domain.FriendLink, error) {
	existing, err := s.store.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, contract.ErrNotFound
	}

	name, description, contact, err := validateFriendLinkTexts(input.Name, input.Description, input.Contact)
	if err != nil {
		return nil, err
	}
	rawURL, normalizedURL, err := validateAndNormalizeURL(input.URL)
	if err != nil {
		return nil, err
	}
	status := strings.TrimSpace(input.Status)
	if status == "" {
		status = existing.Status
	}
	if !isValidFriendLinkStatus(status) {
		return nil, contract.ErrFriendLinkStatusInvalid
	}
	reviewNote, err := cleanOptionalText(input.ReviewNote, maxFriendLinkReviewNoteLen)
	if err != nil {
		return nil, err
	}

	dupCount, err := s.store.CountByNormalizedURL(
		ctx,
		normalizedURL,
		[]string{domain.FriendLinkStatusPending, domain.FriendLinkStatusApproved},
		&id,
	)
	if err != nil {
		return nil, err
	}
	if dupCount > 0 {
		return nil, contract.ErrFriendLinkURLExists
	}

	existing.Name = name
	existing.URL = rawURL
	existing.NormalizedURL = normalizedURL
	existing.Logo = ""
	existing.Description = description
	existing.Contact = contact
	existing.Status = status
	existing.SortOrder = input.SortOrder
	existing.ReviewNote = reviewNote

	if err := s.store.Update(ctx, existing); err != nil {
		return nil, err
	}
	return existing, nil
}

// UpdateStatus 后台审核或变更友链状态。
func (s *FriendLinkService) UpdateStatus(ctx context.Context, id uint, status, reviewNote string) error {
	existing, err := s.store.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if existing == nil {
		return contract.ErrNotFound
	}
	cleanStatus := strings.TrimSpace(status)
	if !isValidFriendLinkStatus(cleanStatus) {
		return contract.ErrFriendLinkStatusInvalid
	}
	cleanNote, err := cleanOptionalText(reviewNote, maxFriendLinkReviewNoteLen)
	if err != nil {
		return err
	}
	return s.store.UpdateStatus(ctx, id, cleanStatus, cleanNote)
}

// DeleteAdmin 后台软删除友链。
func (s *FriendLinkService) DeleteAdmin(ctx context.Context, id uint) error {
	existing, err := s.store.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if existing == nil {
		return contract.ErrNotFound
	}
	return s.store.Delete(ctx, id)
}

func isValidFriendLinkStatus(status string) bool {
	switch status {
	case domain.FriendLinkStatusPending, domain.FriendLinkStatusApproved, domain.FriendLinkStatusRejected:
		return true
	default:
		return false
	}
}

func hasControlChars(s string) bool {
	for _, r := range s {
		if unicode.IsControl(r) {
			return true
		}
	}
	return false
}

func cleanOptionalText(raw string, maxRunes int) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	for _, r := range trimmed {
		if r == '\n' || r == '\r' || r == '\t' {
			continue
		}
		if unicode.IsControl(r) {
			return "", contract.ErrFriendLinkInvalid
		}
	}
	if utf8.RuneCountInString(trimmed) > maxRunes {
		return "", contract.ErrFriendLinkInvalid
	}
	return trimmed, nil
}

func validateFriendLinkTexts(rawName, rawDesc, rawContact string) (string, string, string, error) {
	name := strings.TrimSpace(rawName)
	if name == "" || hasControlChars(name) || utf8.RuneCountInString(name) > maxFriendLinkNameLen {
		return "", "", "", contract.ErrFriendLinkInvalid
	}
	desc, err := cleanOptionalText(rawDesc, maxFriendLinkDescLen)
	if err != nil {
		return "", "", "", err
	}
	contact, err := cleanOptionalText(rawContact, maxFriendLinkContactLen)
	if err != nil {
		return "", "", "", err
	}
	return name, desc, contact, nil
}

// validateAndNormalizeURL 仅允许标准 http/https 域名链接（禁止裸 IP、非标准端口、认证信息），并按规范域名去重。
func validateAndNormalizeURL(raw string) (string, string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || hasControlChars(trimmed) || utf8.RuneCountInString(trimmed) > maxFriendLinkURLLen {
		return "", "", contract.ErrFriendLinkURLInvalid
	}
	parsed, err := url.ParseRequestURI(trimmed)
	if err != nil || parsed.User != nil {
		return "", "", contract.ErrFriendLinkURLInvalid
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", "", contract.ErrFriendLinkURLInvalid
	}
	hostname := strings.ToLower(strings.TrimSpace(parsed.Hostname()))
	if hostname == "" ||
		hostname == "localhost" ||
		strings.HasPrefix(hostname, ".") ||
		strings.HasSuffix(hostname, ".") ||
		strings.Contains(hostname, "..") ||
		strings.HasSuffix(hostname, ".local") ||
		strings.HasSuffix(hostname, ".internal") ||
		strings.HasSuffix(hostname, ".localhost") ||
		net.ParseIP(hostname) != nil ||
		!strings.Contains(hostname, ".") {
		return "", "", contract.ErrFriendLinkURLInvalid
	}
	port := parsed.Port()
	if port != "" && !((scheme == "http" && port == "80") || (scheme == "https" && port == "443")) {
		return "", "", contract.ErrFriendLinkURLInvalid
	}

	canonicalDomain := strings.TrimPrefix(hostname, "www.")
	if canonicalDomain == "" || !strings.Contains(canonicalDomain, ".") {
		return "", "", contract.ErrFriendLinkURLInvalid
	}
	return trimmed, canonicalDomain, nil
}
