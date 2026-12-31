// Package http takes page views from the site and shows the report to the admin app.
package http

import (
	"errors"
	nethttp "net/http"

	"github.com/gin-gonic/gin"
	"github.com/korwlik23/go-api-starter/internal/modules/analytics/domain"
	platformmiddleware "github.com/korwlik23/go-api-starter/internal/platform/middleware"
	"github.com/korwlik23/go-api-starter/internal/platform/response"
)

func writeError(ctx *gin.Context, err error) {
	switch {
	case errors.Is(err, domain.ErrConsentRequired):
		writeProblem(ctx, nethttp.StatusBadRequest, "consent_required", "Page views are counted only after consent.", err)
	case errors.Is(err, domain.ErrInvalidView):
		writeProblem(ctx, nethttp.StatusBadRequest, "invalid_page_view", "The page view is not valid.", err)
	case errors.Is(err, domain.ErrInvalidRange):
		writeProblem(ctx, nethttp.StatusBadRequest, "invalid_range", "Ask for 1 to 366 days.", err)
	default:
		writeProblem(ctx, nethttp.StatusInternalServerError, "analytics_failed", "The request could not be completed.", err)
	}
}

func writeProblem(ctx *gin.Context, status int, code, detail string, cause error) {
	ctx.Header("Cache-Control", "no-store")
	response.WriteProblem(ctx, status, platformmiddleware.RequestIDFromContext(ctx.Request.Context()), response.NewProblem(code, detail, nil, cause))
}
