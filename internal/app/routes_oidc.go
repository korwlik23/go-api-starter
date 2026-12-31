package app

import "github.com/gin-gonic/gin"

func RegisterOIDCRoutes(router *gin.RouterGroup, runtime oidcRuntime, identity identityRuntime) {
	if router == nil || runtime.login == nil || runtime.links == nil || runtime.readGuard == nil || runtime.manageGuard == nil {
		return
	}
	router.GET("/auth/oidc/providers", runtime.login.Providers)
	protected := router.Group("")
	protected.Use(identity.authenticate, identity.csrf)
	protected.POST("/auth/oidc/:provider/start", identity.rateLimits.Login, runtime.login.Start)
	protected.POST("/auth/oidc/:provider/callback", identity.rateLimits.Login, runtime.login.Callback)
	protected.GET("/users/:user_id/oidc-identities", runtime.readGuard, runtime.links.List)
	protected.POST("/users/:user_id/oidc-identities", runtime.manageGuard, runtime.links.Link)
	protected.DELETE("/users/:user_id/oidc-identities/:identity_id", runtime.manageGuard, runtime.links.Unlink)
}
