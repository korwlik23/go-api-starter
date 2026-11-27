package http

import (
	"context"
	"errors"
	nethttp "net/http"
	"strings"

	"github.com/gin-gonic/gin"
	adminapi "github.com/korwlik23/go-api-starter/internal/generated/admin"
	authapp "github.com/korwlik23/go-api-starter/internal/modules/identity/application/auth"
	identitydomain "github.com/korwlik23/go-api-starter/internal/modules/identity/domain"
	platformmiddleware "github.com/korwlik23/go-api-starter/internal/platform/middleware"
)

var ErrInvalidRegistrationHandler = errors.New("invalid registration handler dependencies")

type registrationExecutor interface {
	Execute(context.Context, authapp.RegisterCommand) error
}

type RegistrationHandler struct{ executor registrationExecutor }

func NewRegistrationHandler(executor registrationExecutor) (*RegistrationHandler, error) {
	if executor == nil {
		return nil, ErrInvalidRegistrationHandler
	}
	return &RegistrationHandler{executor: executor}, nil
}

func (handler *RegistrationHandler) Register(ctx *gin.Context) {
	if !requireAnonymousIdentitySession(ctx) {
		return
	}
	var request adminapi.RegistrationRequest
	if err := decodeStrictJSON(ctx, &request); err != nil || strings.TrimSpace(string(request.Email)) == "" {
		writeLoginProblem(ctx, nethttp.StatusBadRequest, "request_invalid", "The request body is invalid.", err)
		return
	}
	command := authapp.RegisterCommand{Email: string(request.Email)}
	if request.DisplayName != nil {
		command.DisplayName = *request.DisplayName
	}
	if err := handler.executor.Execute(ctx.Request.Context(), command); errors.Is(err, authapp.ErrInvalidRegistrationCommand) {
		writeLoginProblem(ctx, nethttp.StatusUnprocessableEntity, "registration_invalid", "The registration details are invalid.", nil)
		return
	} else if err != nil {
		writeLoginProblem(ctx, nethttp.StatusInternalServerError, "internal_error", "The request could not be completed.", err)
		return
	}
	writeAcceptedIdentityRequest(ctx)
}

func requireAnonymousIdentitySession(ctx *gin.Context) bool {
	session, ok := platformmiddleware.SessionFromContext(ctx.Request.Context())
	if !ok {
		writeLoginProblem(ctx, nethttp.StatusUnauthorized, "authentication_required", "An anonymous session is required.", nil)
		return false
	}
	if session.State != identitydomain.SessionStateAnonymous {
		writeLoginProblem(ctx, nethttp.StatusForbidden, "anonymous_session_required", "An anonymous session is required.", nil)
		return false
	}
	return true
}

func writeAcceptedIdentityRequest(ctx *gin.Context) {
	ctx.Header("Cache-Control", "no-store")
	ctx.JSON(nethttp.StatusAccepted, adminapi.RecoveryAcceptedResponse{Status: adminapi.Accepted})
}
