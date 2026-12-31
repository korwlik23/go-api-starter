package app

import "github.com/gin-gonic/gin"

func RegisterJWTRoutes(router *gin.RouterGroup, runtime jwtRuntime, identity identityRuntime) {
	if router == nil || runtime.tokens == nil || runtime.issueGuard == nil || runtime.issueLimit == nil {
		return
	}
	router.GET("/auth/jwks", runtime.tokens.Keys)
	protected := router.Group("")
	protected.Use(identity.authenticate, identity.csrf)
	protected.POST("/auth/tokens", runtime.issueLimit, runtime.issueGuard, runtime.tokens.Issue)
}
