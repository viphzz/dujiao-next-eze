package channelpricesynchttp

import "github.com/gin-gonic/gin"

// RegisterAdminRoutes 注册直冲渠道自动调价后台路由。
func RegisterAdminRoutes(admin gin.IRoutes, handler *AdminHandler) {
	if admin == nil || handler == nil {
		panic("channelpricesync admin routes: required dependency is nil")
	}
	admin.GET("/channel-price-sync", handler.GetConfig)
	admin.PUT("/channel-price-sync", handler.UpdateConfig)
	admin.POST("/channel-price-sync/preview", handler.Preview)
	admin.POST("/channel-price-sync/run", handler.Run)
}
