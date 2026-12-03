package app

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/korwlik23/go-api-starter/internal/modular"
	platformmiddleware "github.com/korwlik23/go-api-starter/internal/platform/middleware"
	"github.com/korwlik23/go-api-starter/internal/platform/response"
)

var errModuleRouteGateInput = errors.New("app: module route gate needs a registry and module state")

// newModuleRouteGate answers 404 for every route a disabled module declares in
// its manifest, before any handler or auth middleware runs. Handlers stay
// registered either way, so turning a module on or off needs no rewiring and a
// module cannot forget to check its own state.
func newModuleRouteGate(
	registry *modular.Registry,
	enabled map[string]bool,
) (gin.HandlerFunc, error) {
	if registry == nil || enabled == nil {
		return nil, errModuleRouteGateInput
	}
	hidden := make(map[string]struct{})
	for _, manifest := range registry.Ordered() {
		if enabled[manifest.ID] {
			continue
		}
		for _, route := range manifest.Routes {
			hidden[route.Method+" "+route.Path] = struct{}{}
		}
	}
	return func(ctx *gin.Context) {
		if len(hidden) == 0 || ctx.FullPath() == "" {
			ctx.Next()
			return
		}
		if _, off := hidden[ctx.Request.Method+" "+ctx.FullPath()]; off {
			response.WriteProblem(
				ctx,
				http.StatusNotFound,
				platformmiddleware.RequestIDFromContext(ctx.Request.Context()),
				response.NewProblem("not_found", "The requested resource was not found.", nil, nil),
			)
			return
		}
		ctx.Next()
	}, nil
}
