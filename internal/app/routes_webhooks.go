package app

import "github.com/gin-gonic/gin"

func RegisterWebhookRoutes(router *gin.RouterGroup, runtime webhooksRuntime, identity identityRuntime) {
	if router == nil || runtime.endpoints == nil || runtime.deliveries == nil ||
		runtime.readGuard == nil || runtime.manageGuard == nil || runtime.testLimit == nil {
		return
	}
	protected := router.Group("/webhooks")
	protected.Use(identity.authenticate, identity.csrf)
	protected.GET("", runtime.readGuard, runtime.endpoints.List)
	protected.POST("", runtime.manageGuard, runtime.endpoints.Create)
	protected.PUT("/:webhook_id", runtime.manageGuard, runtime.endpoints.Update)
	protected.DELETE("/:webhook_id", runtime.manageGuard, runtime.endpoints.Delete)
	protected.POST("/:webhook_id/secret", runtime.manageGuard, runtime.endpoints.RotateSecret)
	protected.POST("/:webhook_id/test", runtime.testLimit, runtime.manageGuard, runtime.deliveries.Test)
	protected.GET("/:webhook_id/deliveries", runtime.readGuard, runtime.deliveries.List)
}
