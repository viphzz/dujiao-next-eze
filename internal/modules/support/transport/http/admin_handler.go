package supporthttp

import (
	"errors"
	"strconv"
	"strings"

	settingsmessaging "github.com/dujiao-next/internal/modules/settings/schema/messaging"
	"github.com/dujiao-next/internal/modules/support/application"
	"github.com/dujiao-next/internal/modules/support/contract"
	"github.com/dujiao-next/internal/platform/http/ginutil"
	"github.com/dujiao-next/internal/platform/http/response"

	"github.com/gin-gonic/gin"
)

// AdminHandler 处理后台客服工作台与客服排班配置请求。
type AdminHandler struct {
	service *application.Service
}

// NewAdminHandler 创建后台客服 Handler。
func NewAdminHandler(service *application.Service) *AdminHandler {
	return &AdminHandler{service: service}
}

// GetConfig 获取在线客服配置及当前实时运行状态。
func (h *AdminHandler) GetConfig(c *gin.Context) {
	cfg, err := h.service.GetConfig()
	if err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.settings_fetch_failed", err)
		return
	}
	status := h.service.EvaluateOnlineStatus()
	response.Success(c, gin.H{
		"config": cfg,
		"status": status,
	})
}

// UpdateConfig 更新在线客服排班、并发人数与超时设置。
func (h *AdminHandler) UpdateConfig(c *gin.Context) {
	var req settingsmessaging.SupportConfig
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}
	updated, err := h.service.UpdateConfig(req)
	if err != nil {
		if errors.Is(err, settingsmessaging.ErrSupportConfigInvalid) {
			ginutil.RespondErrorWithMsg(c, response.CodeBadRequest, err.Error(), nil)
			return
		}
		ginutil.RespondError(c, response.CodeInternal, "error.settings_save_failed", err)
		return
	}
	response.Success(c, gin.H{
		"config": updated,
		"status": h.service.EvaluateOnlineStatus(),
	})
}

// GetUnreadCount 统计后台未读客服消息总数。
func (h *AdminHandler) GetUnreadCount(c *gin.Context) {
	count, err := h.service.AdminCountUnread()
	if err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.internal_server_error", err)
		return
	}
	response.Success(c, gin.H{"unread_count": count})
}

// ListSessions 分页查询客服会话列表。
func (h *AdminHandler) ListSessions(c *gin.Context) {
	page, pageSize := ginutil.ParsePagination(c)
	items, total, err := h.service.AdminListSessions(contract.SessionListFilter{
		Status:   c.Query("status"),
		Search:   c.Query("search"),
		Page:     page,
		PageSize: pageSize,
	})
	if err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.internal_server_error", err)
		return
	}
	response.SuccessWithPage(c, items, response.BuildPagination(page, pageSize, total))
}

// ListSessionMessages 查看会话消息并清零未读数。
func (h *AdminHandler) ListSessionMessages(c *gin.Context) {
	id, err := ginutil.ParseParamUint(c, "id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}
	afterID, _ := strconv.ParseUint(strings.TrimSpace(c.Query("after_id")), 10, 64)
	session, msgs, err := h.service.AdminGetSessionMessages(id, uint(afterID))
	if err != nil {
		respondSupportError(c, err)
		return
	}
	response.Success(c, gin.H{
		"session":  session,
		"messages": msgs,
	})
}

type adminReplyRequest struct {
	Content string `json:"content" binding:"required"`
}

// ReplySession 管理员向访客发送纯文本回复。
func (h *AdminHandler) ReplySession(c *gin.Context) {
	id, err := ginutil.ParseParamUint(c, "id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}
	var req adminReplyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}
	session, msg, err := h.service.AdminReplySession(id, req.Content)
	if err != nil {
		respondSupportError(c, err)
		return
	}
	response.Success(c, gin.H{
		"session": session,
		"message": msg,
	})
}

// AcceptSession 手动接入排队中的会话。
func (h *AdminHandler) AcceptSession(c *gin.Context) {
	id, err := ginutil.ParseParamUint(c, "id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}
	session, err := h.service.AdminAcceptSession(id)
	if err != nil {
		respondSupportError(c, err)
		return
	}
	response.Success(c, session)
}

// CloseSession 管理员关闭会话。
func (h *AdminHandler) CloseSession(c *gin.Context) {
	id, err := ginutil.ParseParamUint(c, "id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}
	if err := h.service.AdminCloseSession(id); err != nil {
		respondSupportError(c, err)
		return
	}
	response.Success(c, gin.H{"ok": true})
}
