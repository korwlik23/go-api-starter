// Package http exposes webhook management to the admin app.
package http

import (
	"errors"
	nethttp "net/http"

	"github.com/gin-gonic/gin"
	identitydomain "github.com/korwlik23/go-api-starter/internal/modules/identity/domain"
	webhooksapp "github.com/korwlik23/go-api-starter/internal/modules/webhooks/application"
	"github.com/korwlik23/go-api-starter/internal/modules/webhooks/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/webhooks/ports"
	platformmiddleware "github.com/korwlik23/go-api-starter/internal/platform/middleware"
	"github.com/korwlik23/go-api-starter/internal/platform/response"
)

func currentActor(ctx *gin.Context) (webhooksapp.Actor, bool) {
	session, ok := platformmiddleware.SessionFromContext(ctx.Request.Context())
	if !ok || session.State != identitydomain.SessionStateAuthenticated || session.UserID == nil || *session.UserID == "" {
		writeProblem(ctx, nethttp.StatusUnauthorized, "authentication_required", "Authentication is required.", nil)
		return webhooksapp.Actor{}, false
	}
	return webhooksapp.Actor{UserID: *session.UserID, RequestID: platformmiddleware.RequestIDFromContext(ctx.Request.Context())}, true
}

func writeServiceError(ctx *gin.Context, err error) {
	switch {
	case errors.Is(err, webhooksapp.ErrInvalidTarget):
		writeProblem(ctx, nethttp.StatusBadRequest, "webhook_url_not_allowed", "The URL must be a public https address.", err)
	case errors.Is(err, domain.ErrInvalidEndpoint), errors.Is(err, webhooksapp.ErrInvalidRequest):
		writeProblem(ctx, nethttp.StatusBadRequest, "invalid_request", "The webhook request is not valid.", err)
	case errors.Is(err, ports.ErrNotFound):
		writeProblem(ctx, nethttp.StatusNotFound, "not_found", "The webhook was not found.", err)
	case errors.Is(err, domain.ErrVersionConflict):
		writeProblem(ctx, nethttp.StatusConflict, "version_conflict", "The webhook was changed by someone else.", err)
	case errors.Is(err, webhooksapp.ErrTooManyEndpoints):
		writeProblem(ctx, nethttp.StatusConflict, "webhook_limit_reached", "The number of webhooks has reached its limit.", err)
	case errors.Is(err, webhooksapp.ErrEndpointDisabled):
		writeProblem(ctx, nethttp.StatusConflict, "webhook_disabled", "Turn the webhook on before testing it.", err)
	default:
		writeProblem(ctx, nethttp.StatusInternalServerError, "webhook_request_failed", "The webhook request could not be completed.", err)
	}
}

func writeInvalidBody(ctx *gin.Context, cause error) {
	writeProblem(ctx, nethttp.StatusBadRequest, "invalid_request", "The request body is not valid.", cause)
}

func writeProblem(ctx *gin.Context, status int, code, detail string, cause error) {
	response.WriteProblem(ctx, status, platformmiddleware.RequestIDFromContext(ctx.Request.Context()), response.NewProblem(code, detail, nil, cause))
}
