package supporthttp

import (
	"github.com/gin-gonic/gin"
)

// RegisterPublicRoutes 注册前台公开客服路由（各自挂载独立限流中间件）。
func RegisterPublicRoutes(
	public *gin.RouterGroup,
	handler *PublicHandler,
	readLimit gin.HandlerFunc,
	createLimit gin.HandlerFunc,
	msgLimit gin.HandlerFunc,
) {
	public.GET("/support/status", readLimit, handler.GetStatus)
	public.POST("/support/sessions", createLimit, handler.CreateSession)
	public.GET("/support/sessions/:key/messages", readLimit, handler.ListMessages)
	public.POST("/support/sessions/:key/messages", msgLimit, handler.SendMessage)
	public.POST("/support/sessions/:key/close", msgLimit, handler.CloseSession)
}

// RegisterAdminRoutes 注册后台在线客服路由（显式注册到 admin 根组以便 RBAC 扫描校验）。
func RegisterAdminRoutes(admin gin.IRoutes, handler *AdminHandler) {
	admin.GET("/support/config", handler.GetConfig)
	admin.PUT("/support/config", handler.UpdateConfig)
	admin.GET("/support/unread-count", handler.GetUnreadCount)
	admin.GET("/support/sessions", handler.ListSessions)
	admin.GET("/support/sessions/:id/messages", handler.ListSessionMessages)
	admin.POST("/support/sessions/:id/reply", handler.ReplySession)
	admin.POST("/support/sessions/:id/accept", handler.AcceptSession)
	admin.POST("/support/sessions/:id/close", handler.CloseSession)
}
