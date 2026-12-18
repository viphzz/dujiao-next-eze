package contenthttp

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	contentapp "github.com/dujiao-next/internal/modules/content/application"
	contentcontract "github.com/dujiao-next/internal/modules/content/contract"
	contentdomain "github.com/dujiao-next/internal/modules/content/domain"
	"github.com/dujiao-next/internal/platform/http/ginutil"
	"github.com/dujiao-next/internal/platform/http/response"
	"github.com/gin-gonic/gin"
)

const maxFriendLinkApplyBodyBytes int64 = 8 * 1024

// PublicFriendLinkDTO 对外展示的友链精简字段（不包含联系方式、IP、审核备注与图标）。
type PublicFriendLinkDTO struct {
	ID          uint   `json:"id"`
	Name        string `json:"name"`
	URL         string `json:"url"`
	Description string `json:"description"`
	SortOrder   int    `json:"sort_order"`
}

// FriendLinkPublicUseCases 是公开 Handler 需要的友链能力。
type FriendLinkPublicUseCases interface {
	IsApplyEnabled(ctx context.Context) (bool, error)
	ListPublic(ctx context.Context) ([]contentdomain.FriendLink, error)
	Apply(ctx context.Context, input contentapp.ApplyFriendLinkInput) (*contentdomain.FriendLink, error)
}

// FriendLinkAdminUseCases 是后台 Handler 需要的友链能力。
type FriendLinkAdminUseCases interface {
	IsApplyEnabled(ctx context.Context) (bool, error)
	SetApplyEnabled(ctx context.Context, enabled bool) error
	ListAdmin(ctx context.Context, query contentcontract.FriendLinkQuery) ([]contentdomain.FriendLink, int64, int64, error)
	CreateAdmin(ctx context.Context, input contentapp.AdminFriendLinkInput) (*contentdomain.FriendLink, error)
	UpdateAdmin(ctx context.Context, id uint, input contentapp.AdminFriendLinkInput) (*contentdomain.FriendLink, error)
	UpdateStatus(ctx context.Context, id uint, status, reviewNote string) error
	DeleteAdmin(ctx context.Context, id uint) error
}

// FriendLinkPublicHandler 处理公开友链展示与自助申请。
type FriendLinkPublicHandler struct {
	service FriendLinkPublicUseCases
}

// NewFriendLinkPublicHandler 创建公开友链 Handler。
func NewFriendLinkPublicHandler(service FriendLinkPublicUseCases) *FriendLinkPublicHandler {
	return &FriendLinkPublicHandler{service: service}
}

// GetPublicFriendLinks 获取已审核通过的友情链接列表与申请开放状态。
func (h *FriendLinkPublicHandler) GetPublicFriendLinks(c *gin.Context) {
	ctx := c.Request.Context()
	links, err := h.service.ListPublic(ctx)
	if err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.friend_link_fetch_failed", err)
		return
	}
	applyEnabled, err := h.service.IsApplyEnabled(ctx)
	if err != nil {
		applyEnabled = true
	}

	dtos := make([]PublicFriendLinkDTO, 0, len(links))
	for _, item := range links {
		dtos = append(dtos, PublicFriendLinkDTO{
			ID:          item.ID,
			Name:        item.Name,
			URL:         item.URL,
			Description: item.Description,
			SortOrder:   item.SortOrder,
		})
	}
	response.Success(c, gin.H{
		"items":         dtos,
		"apply_enabled": applyEnabled,
	})
}

type applyFriendLinkRequest struct {
	Name        string `json:"name" binding:"required"`
	URL         string `json:"url" binding:"required"`
	Description string `json:"description"`
	Contact     string `json:"contact"`
	WebsiteHP   string `json:"website_hp"`
}

// ApplyFriendLink 前台访客提交友链申请（限制 8KB 请求体并进入待审核队列）。
func (h *FriendLinkPublicHandler) ApplyFriendLink(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxFriendLinkApplyBodyBytes)

	var req applyFriendLinkRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			ginutil.RespondError(c, response.CodeBadRequest, "error.friend_link_invalid", nil)
			return
		}
		ginutil.RespondBindError(c, err)
		return
	}

	link, err := h.service.Apply(c.Request.Context(), contentapp.ApplyFriendLinkInput{
		Name:        req.Name,
		URL:         req.URL,
		Description: req.Description,
		Contact:     req.Contact,
		WebsiteHP:   req.WebsiteHP,
		ApplicantIP: c.ClientIP(),
	})
	if err != nil {
		respondFriendLinkError(c, "error.friend_link_apply_failed", err)
		return
	}
	response.Success(c, gin.H{
		"id":     link.ID,
		"status": link.Status,
	})
}

// FriendLinkAdminHandler 处理后台友链管理。
type FriendLinkAdminHandler struct {
	service FriendLinkAdminUseCases
}

// NewFriendLinkAdminHandler 创建后台友链 Handler。
func NewFriendLinkAdminHandler(service FriendLinkAdminUseCases) *FriendLinkAdminHandler {
	return &FriendLinkAdminHandler{service: service}
}

// GetAdminFriendLinks 获取后台友链分页列表、待审核数量与申请开关状态。
func (h *FriendLinkAdminHandler) GetAdminFriendLinks(c *gin.Context) {
	ctx := c.Request.Context()
	page, pageSize := ginutil.ParsePagination(c)
	items, total, pendingCount, err := h.service.ListAdmin(ctx, contentcontract.FriendLinkQuery{
		Page:     page,
		PageSize: pageSize,
		Status:   c.Query("status"),
		Search:   c.Query("search"),
	})
	if err != nil {
		respondFriendLinkError(c, "error.friend_link_fetch_failed", err)
		return
	}
	applyEnabled, err := h.service.IsApplyEnabled(ctx)
	if err != nil {
		applyEnabled = true
	}

	response.Success(c, gin.H{
		"items":         items,
		"pending_count": pendingCount,
		"apply_enabled": applyEnabled,
		"pagination":    response.BuildPagination(page, pageSize, total),
	})
}

type updateFriendLinkConfigRequest struct {
	ApplyEnabled *bool `json:"apply_enabled" binding:"required"`
}

// UpdateFriendLinkConfig 后台开关前台友链自助申请。
func (h *FriendLinkAdminHandler) UpdateFriendLinkConfig(c *gin.Context) {
	var req updateFriendLinkConfigRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}
	if err := h.service.SetApplyEnabled(c.Request.Context(), *req.ApplyEnabled); err != nil {
		respondFriendLinkError(c, "error.settings_save_failed", err)
		return
	}
	response.Success(c, gin.H{
		"apply_enabled": *req.ApplyEnabled,
	})
}

type adminFriendLinkRequest struct {
	Name        string `json:"name" binding:"required"`
	URL         string `json:"url" binding:"required"`
	Description string `json:"description"`
	Contact     string `json:"contact"`
	Status      string `json:"status"`
	SortOrder   int    `json:"sort_order"`
	ReviewNote  string `json:"review_note"`
}

// CreateFriendLink 后台创建友链。
func (h *FriendLinkAdminHandler) CreateFriendLink(c *gin.Context) {
	var req adminFriendLinkRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}

	link, err := h.service.CreateAdmin(c.Request.Context(), contentapp.AdminFriendLinkInput{
		Name:        req.Name,
		URL:         req.URL,
		Description: req.Description,
		Contact:     req.Contact,
		Status:      req.Status,
		SortOrder:   req.SortOrder,
		ReviewNote:  req.ReviewNote,
	})
	if err != nil {
		respondFriendLinkError(c, "error.friend_link_create_failed", err)
		return
	}
	response.Success(c, link)
}

// UpdateFriendLink 后台更新友链。
func (h *FriendLinkAdminHandler) UpdateFriendLink(c *gin.Context) {
	id, ok := parseUintParam(c, "id")
	if !ok {
		return
	}
	var req adminFriendLinkRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}

	link, err := h.service.UpdateAdmin(c.Request.Context(), id, contentapp.AdminFriendLinkInput{
		Name:        req.Name,
		URL:         req.URL,
		Description: req.Description,
		Contact:     req.Contact,
		Status:      req.Status,
		SortOrder:   req.SortOrder,
		ReviewNote:  req.ReviewNote,
	})
	if err != nil {
		respondFriendLinkError(c, "error.friend_link_update_failed", err)
		return
	}
	response.Success(c, link)
}

type patchFriendLinkStatusRequest struct {
	Status     string `json:"status" binding:"required"`
	ReviewNote string `json:"review_note"`
}

// PatchFriendLinkStatus 后台审核或更新友链状态。
func (h *FriendLinkAdminHandler) PatchFriendLinkStatus(c *gin.Context) {
	id, ok := parseUintParam(c, "id")
	if !ok {
		return
	}
	var req patchFriendLinkStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}

	if err := h.service.UpdateStatus(c.Request.Context(), id, req.Status, req.ReviewNote); err != nil {
		respondFriendLinkError(c, "error.friend_link_update_failed", err)
		return
	}
	response.Success(c, nil)
}

// DeleteFriendLink 后台删除友链。
func (h *FriendLinkAdminHandler) DeleteFriendLink(c *gin.Context) {
	id, ok := parseUintParam(c, "id")
	if !ok {
		return
	}
	if err := h.service.DeleteAdmin(c.Request.Context(), id); err != nil {
		respondFriendLinkError(c, "error.friend_link_delete_failed", err)
		return
	}
	response.Success(c, nil)
}

func parseUintParam(c *gin.Context, name string) (uint, bool) {
	parsed, err := strconv.ParseUint(c.Param(name), 10, 64)
	if err != nil || parsed == 0 {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", nil)
		return 0, false
	}
	return uint(parsed), true
}

func respondFriendLinkError(c *gin.Context, fallbackKey string, err error) {
	switch {
	case errors.Is(err, contentcontract.ErrNotFound):
		ginutil.RespondError(c, response.CodeNotFound, "error.friend_link_not_found", nil)
	case errors.Is(err, contentcontract.ErrFriendLinkApplyDisabled):
		ginutil.RespondError(c, response.CodeForbidden, "error.friend_link_apply_disabled", nil)
	case errors.Is(err, contentcontract.ErrFriendLinkURLInvalid):
		ginutil.RespondError(c, response.CodeBadRequest, "error.friend_link_url_invalid", nil)
	case errors.Is(err, contentcontract.ErrFriendLinkURLExists):
		ginutil.RespondError(c, response.CodeBadRequest, "error.friend_link_url_exists", nil)
	case errors.Is(err, contentcontract.ErrFriendLinkInvalid):
		ginutil.RespondError(c, response.CodeBadRequest, "error.friend_link_invalid", nil)
	case errors.Is(err, contentcontract.ErrFriendLinkStatusInvalid):
		ginutil.RespondError(c, response.CodeBadRequest, "error.friend_link_status_invalid", nil)
	case errors.Is(err, contentcontract.ErrFriendLinkRateLimited):
		ginutil.RespondError(c, response.CodeTooManyRequests, "error.friend_link_rate_limited", nil)
	default:
		ginutil.RespondError(c, response.CodeInternal, fallbackKey, err)
	}
}
