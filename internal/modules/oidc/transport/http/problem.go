// Package http serves signing in through a provider and the links of a user.
package http

import (
	"encoding/json"
	"errors"
	nethttp "net/http"

	"github.com/gin-gonic/gin"
	"github.com/korwlik23/go-api-starter/internal/modules/oidc/application"
	"github.com/korwlik23/go-api-starter/internal/modules/oidc/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/oidc/ports"
	platformmiddleware "github.com/korwlik23/go-api-starter/internal/platform/middleware"
	"github.com/korwlik23/go-api-starter/internal/platform/response"
)

const maximumBodyBytes = 16 << 10

func readBody(ctx *gin.Context, target any) bool {
	decoder := json.NewDecoder(nethttp.MaxBytesReader(ctx.Writer, ctx.Request.Body, maximumBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeProblem(ctx, nethttp.StatusBadRequest, "invalid_request", "The request body is not valid.", err)
		return false
	}
	return true
}

func writeServiceError(ctx *gin.Context, err error) {
	switch {
	case errors.Is(err, application.ErrUnknownProvider):
		writeProblem(ctx, nethttp.StatusNotFound, "provider_not_found", "This sign-in provider is not available.", nil)
	case errors.Is(err, application.ErrInvalidLogin):
		writeProblem(ctx, nethttp.StatusUnauthorized, "oidc_login_invalid", "The sign-in could not be checked. Start again.", err)
	case errors.Is(err, application.ErrNoAccount):
		writeProblem(ctx, nethttp.StatusForbidden, "oidc_no_account", "No active account is linked to this identity.", nil)
	case errors.Is(err, ports.ErrProviderUnavailable):
		writeProblem(ctx, nethttp.StatusBadGateway, "oidc_provider_unavailable", "The sign-in provider did not answer as expected.", err)
	case errors.Is(err, domain.ErrInvalidSubject):
		writeProblem(ctx, nethttp.StatusBadRequest, "invalid_request", "The subject is not valid.", nil)
	case errors.Is(err, ports.ErrAlreadyLinked):
		writeProblem(ctx, nethttp.StatusConflict, "oidc_already_linked", "The user or the identity is linked already.", nil)
	case errors.Is(err, ports.ErrNotFound), errors.Is(err, ports.ErrUnknownUser):
		writeProblem(ctx, nethttp.StatusNotFound, "not_found", "The user or the link was not found.", nil)
	default:
		writeProblem(ctx, nethttp.StatusInternalServerError, "oidc_request_failed", "The request could not be completed.", err)
	}
}

func writeProblem(ctx *gin.Context, status int, code, detail string, cause error) {
	response.WriteProblem(ctx, status, platformmiddleware.RequestIDFromContext(ctx.Request.Context()), response.NewProblem(code, detail, nil, cause))
}
