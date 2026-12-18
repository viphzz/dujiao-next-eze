package channelpricesynchttp

import (
	"context"

	channelpricesyncapp "github.com/dujiao-next/internal/modules/channelpricesync/application"
	settingsintegration "github.com/dujiao-next/internal/modules/settings/schema/integration"
	"github.com/dujiao-next/internal/platform/http/ginutil"
	"github.com/dujiao-next/internal/platform/http/response"

	"github.com/gin-gonic/gin"
)

// AdminService 定义直冲渠道自动调价 HTTP 处理器依赖的应用端口。
type AdminService interface {
	GetConfigView() (*channelpricesyncapp.ConfigView, error)
	UpdateConfig(input settingsintegration.ChannelPriceSyncConfig) (*channelpricesyncapp.ConfigView, error)
	Preview(ctx context.Context, override *settingsintegration.ChannelPriceSyncConfig) (*channelpricesyncapp.PreviewResult, error)
	RunSync(ctx context.Context, scheduled bool) (*channelpricesyncapp.PreviewResult, error)
	RunSyncWithOptions(ctx context.Context, scheduled bool, ignoreDebounce bool) (*channelpricesyncapp.PreviewResult, error)
}

type runSyncRequest struct {
	IgnoreDebounce bool `json:"ignore_debounce"`
}

// AdminHandler 处理后台直冲渠道自动调价接口请求。
type AdminHandler struct {
	service AdminService
}

// NewAdminHandler 创建直冲渠道自动调价后台处理器。
func NewAdminHandler(service AdminService) *AdminHandler {
	if service == nil {
		panic("channelpricesync admin handler: service is nil")
	}
	return &AdminHandler{service: service}
}

// GetConfig 返回直冲渠道调价配置及预置/已绑定 SKU 详情。
func (h *AdminHandler) GetConfig(c *gin.Context) {
	view, err := h.service.GetConfigView()
	if err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.channel_price_sync_fetch_failed", err)
		return
	}
	response.Success(c, view)
}

// UpdateConfig 保存直冲渠道调价配置。
func (h *AdminHandler) UpdateConfig(c *gin.Context) {
	var req settingsintegration.ChannelPriceSyncConfig
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}
	view, err := h.service.UpdateConfig(req)
	if err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.channel_price_sync_save_failed", err)
		return
	}
	response.Success(c, view)
}

// Preview 拉取 prices.easysub.site 实时数据并测算最新成本与建议售价（不改库）。
func (h *AdminHandler) Preview(c *gin.Context) {
	var override *settingsintegration.ChannelPriceSyncConfig
	if c.Request != nil && c.Request.ContentLength > 0 {
		var req settingsintegration.ChannelPriceSyncConfig
		if err := c.ShouldBindJSON(&req); err != nil {
			ginutil.RespondBindError(c, err)
			return
		}
		override = &req
	}
	result, err := h.service.Preview(c.Request.Context(), override)
	if err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.channel_price_sync_run_failed", err)
		return
	}
	response.Success(c, result)
}

// Run 立即执行一次渠道价格同步并落库更新。
func (h *AdminHandler) Run(c *gin.Context) {
	var req runSyncRequest
	if c.Request != nil && c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			ginutil.RespondBindError(c, err)
			return
		}
	}
	result, err := h.service.RunSyncWithOptions(c.Request.Context(), false, req.IgnoreDebounce)
	if err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.channel_price_sync_run_failed", err)
		return
	}
	response.Success(c, result)
}
