package app

import "github.com/gin-gonic/gin"

func RegisterImportExportRoutes(router *gin.RouterGroup, runtime importExportRuntime, identity identityRuntime) {
	if router == nil || runtime.handler == nil || runtime.exportGuard == nil || runtime.importGuard == nil {
		return
	}
	protected := router.Group("/import-export")
	protected.Use(identity.authenticate, identity.csrf)
	protected.GET("/exports", runtime.exportGuard, runtime.handler.ListExports)
	protected.POST("/exports", runtime.exportGuard, runtime.handler.StartExport)
	protected.GET("/exports/:transfer_id/bundle", runtime.exportGuard, runtime.handler.Download)
	protected.GET("/imports", runtime.importGuard, runtime.handler.ListImports)
	protected.POST("/imports", runtime.importGuard, runtime.handler.Review)
	protected.GET("/imports/:transfer_id", runtime.importGuard, runtime.handler.Import)
	protected.POST("/imports/:transfer_id/confirm", runtime.importGuard, runtime.handler.Confirm)
}
