package supporthttp

import (
	"errors"
	"strconv"
	"strings"

	"github.com/dujiao-next/internal/modules/support/application"
	"github.com/dujiao-next/internal/modules/support/contract"
	"github.com/dujiao-next/internal/platform/http/ginutil"
	"github.com/dujiao-next/internal/platform/http/response"

	"github.com/gin-gonic/gin"
)

const supportTokenHeader = "X-Support-Token"

// PublicHandler 处理前台访客在线客服请求。
type PublicHandler struct {
	service *application.Service
}

// NewPublicHandler 创建前台客服 Handler。
func NewPublicHandler(service *application.Service) *PublicHandler {
	return &PublicHandler{service: service}
}

// GetStatus 返回当前客服在线状态、排班休息时间及排队预估信息。
func (h *PublicHandler) GetStatus(c *gin.Context) {
	status := h.service.EvaluateOnlineStatus()
	response.Success(c, status)
}

type createSessionRequest struct {
	Message string `json:"message"`
}

// CreateSession 创建在线客服会话并返回一次性 VisitorToken（后续读写均需携带）。
func (h *PublicHandler) CreateSession(c *gin.Context) {
	var req createSessionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		// 允许空请求体
		if !strings.Contains(err.Error(), "EOF") {
			ginutil.RespondBindError(c, err)
			return
		}
	}
	dto, err := h.service.CreateVisitorSession(c.ClientIP(), req.Message)
	if err != nil {
		respondSupportError(c, err)
		return
	}
	response.Success(c, dto)
}

// ListMessages 拉取指定会话的消息历史（校验 X-Support-Token）。
func (h *PublicHandler) ListMessages(c *gin.Context) {
	key := c.Param("key")
	token := strings.TrimSpace(c.GetHeader(supportTokenHeader))
	afterID, _ := strconv.ParseUint(strings.TrimSpace(c.Query("after_id")), 10, 64)

	dto, err := h.service.GetVisitorMessages(key, token, uint(afterID))
	if err != nil {
		respondSupportError(c, err)
		return
	}
	response.Success(c, dto)
}

type sendMessageRequest struct {
	Content string `json:"content" binding:"required"`
}

// SendMessage 访客发送纯文本咨询消息。
func (h *PublicHandler) SendMessage(c *gin.Context) {
	key := c.Param("key")
	token := strings.TrimSpace(c.GetHeader(supportTokenHeader))
	var req sendMessageRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}
	sessDTO, msgDTO, err := h.service.SendVisitorMessage(key, token, req.Content)
	if err != nil {
		respondSupportError(c, err)
		return
	}
	response.Success(c, gin.H{
		"session": sessDTO,
		"message": msgDTO,
	})
}

// CloseSession 访客主动关闭会话。
func (h *PublicHandler) CloseSession(c *gin.Context) {
	key := c.Param("key")
	token := strings.TrimSpace(c.GetHeader(supportTokenHeader))
	if err := h.service.CloseVisitorSession(key, token); err != nil {
		respondSupportError(c, err)
		return
	}
	response.Success(c, gin.H{"ok": true})
}

func respondSupportError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, contract.ErrSupportOffline):
		ginutil.RespondError(c, response.CodeBadRequest, "error.support_offline", nil)
	case errors.Is(err, contract.ErrQueueFull):
		ginutil.RespondError(c, response.CodeTooManyRequests, "error.support_queue_full", nil)
	case errors.Is(err, contract.ErrAlreadyHasOpenSession):
		ginutil.RespondError(c, response.CodeTooManyRequests, "error.support_existing_session", nil)
	case errors.Is(err, contract.ErrSessionNotFound):
		ginutil.RespondError(c, response.CodeNotFound, "error.support_session_not_found", nil)
	case errors.Is(err, contract.ErrSessionClosed):
		ginutil.RespondError(c, response.CodeBadRequest, "error.support_session_closed", nil)
	case errors.Is(err, contract.ErrUnauthorized):
		ginutil.RespondError(c, response.CodeUnauthorized, "error.support_unauthorized", nil)
	case errors.Is(err, contract.ErrRateLimited):
		ginutil.RespondError(c, response.CodeTooManyRequests, "error.support_rate_limited", nil)
	case errors.Is(err, contract.ErrMessageLimitReached):
		ginutil.RespondError(c, response.CodeTooManyRequests, "error.support_message_limit", nil)
	case errors.Is(err, contract.ErrMessageInvalid):
		ginutil.RespondError(c, response.CodeBadRequest, "error.support_message_invalid", nil)
	default:
		ginutil.RespondError(c, response.CodeInternal, "error.internal_server_error", err)
	}
}
