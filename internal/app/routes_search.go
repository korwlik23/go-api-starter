package app

import "github.com/gin-gonic/gin"

func RegisterSearchRoutes(router *gin.RouterGroup, runtime searchRuntime, identity identityRuntime) {
	if router == nil || runtime.content == nil || runtime.index == nil || runtime.publicLimit == nil ||
		runtime.contentGuard == nil || runtime.readGuard == nil || runtime.manageGuard == nil {
		return
	}
	if runtime.public != nil {
		router.GET("/public/search/:locale", runtime.publicLimit, runtime.public.Search)
	}
	protected := router.Group("/search")
	protected.Use(identity.authenticate, identity.csrf)
	protected.GET("/content", runtime.contentGuard, runtime.content.Search)
	protected.GET("/index", runtime.readGuard, runtime.index.Status)
	protected.POST("/index/rebuild", runtime.manageGuard, runtime.index.Rebuild)
}
