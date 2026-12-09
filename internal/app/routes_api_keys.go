package app

import "github.com/gin-gonic/gin"

func RegisterAPIKeyRoutes(router *gin.RouterGroup, runtime apiKeysRuntime, identity identityRuntime) {
	if router == nil || runtime.handler == nil || runtime.readGuard == nil || runtime.manageGuard == nil {
		return
	}
	protected := router.Group("")
	protected.Use(identity.authenticate, identity.csrf)
	protected.GET("/api-keys", runtime.readGuard, runtime.handler.List)
	protected.POST("/api-keys", runtime.manageGuard, runtime.handler.Create)
	protected.DELETE("/api-keys/:key_id", runtime.manageGuard, runtime.handler.Revoke)
}
