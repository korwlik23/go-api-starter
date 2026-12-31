package app

import "github.com/gin-gonic/gin"

func RegisterAnalyticsRoutes(router *gin.RouterGroup, runtime analyticsRuntime, identity identityRuntime) {
	if router == nil || runtime.report == nil || runtime.publicLimit == nil || runtime.readGuard == nil {
		return
	}
	if runtime.public != nil {
		router.GET("/public/analytics", runtime.public.Status)
		// No session and no CSRF token: a view belongs to nobody.
		router.POST("/public/analytics/views", runtime.publicLimit, runtime.public.Record)
	}
	protected := router.Group("/analytics")
	protected.Use(identity.authenticate, identity.csrf)
	protected.GET("/report", runtime.readGuard, runtime.report.Report)
}
