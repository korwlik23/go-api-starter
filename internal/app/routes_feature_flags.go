package app

import "github.com/gin-gonic/gin"

func RegisterFeatureFlagRoutes(router *gin.RouterGroup, runtime featureFlagsRuntime, identity identityRuntime) {
	if router == nil || runtime.handler == nil || runtime.readGuard == nil || runtime.manageGuard == nil || runtime.evaluateGuard == nil {
		return
	}
	router.GET("/public/flags", runtime.handler.Public)
	protected := router.Group("")
	protected.Use(identity.authenticate, identity.csrf)
	protected.GET("/feature-flags", runtime.readGuard, runtime.handler.List)
	protected.POST("/feature-flags", runtime.manageGuard, runtime.handler.Create)
	protected.PUT("/feature-flags/:flag_key", runtime.manageGuard, runtime.handler.Update)
	protected.DELETE("/feature-flags/:flag_key", runtime.manageGuard, runtime.handler.Delete)
	protected.GET("/me/feature-flags", runtime.evaluateGuard, runtime.handler.Evaluate)
}
