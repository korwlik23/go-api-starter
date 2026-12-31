package http

import (
	"context"
	"errors"
	"log/slog"
	nethttp "net/http"

	"github.com/gin-gonic/gin"
	adminapi "github.com/korwlik23/go-api-starter/internal/generated/admin"
	identitydomain "github.com/korwlik23/go-api-starter/internal/modules/identity/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/oidc/application"
	"github.com/korwlik23/go-api-starter/internal/modules/oidc/ports"
	platformmiddleware "github.com/korwlik23/go-api-starter/internal/platform/middleware"
)

type login interface {
	Providers() []application.Provider
	Start(ctx context.Context, providerID string, sessionHash [32]byte) (string, error)
	Complete(ctx context.Context, command application.CompleteCommand) (application.SignedIn, error)
}

type LoginHandlerDependencies struct {
	Login       login
	WriteCookie func(ctx *gin.Context, token string)
	// OnRefused is told about every sign-in that was turned down.
	OnRefused func()
	Logger    *slog.Logger
}

type LoginHandler struct{ dependencies LoginHandlerDependencies }

func NewLoginHandler(dependencies LoginHandlerDependencies) (*LoginHandler, error) {
	if dependencies.Login == nil || dependencies.WriteCookie == nil || dependencies.OnRefused == nil || dependencies.Logger == nil {
		return nil, application.ErrInvalidDependencies
	}
	return &LoginHandler{dependencies: dependencies}, nil
}

func (handler *LoginHandler) Providers(ctx *gin.Context) {
	body := adminapi.OIDCProviderList{Items: []adminapi.OIDCProvider{}}
	for _, provider := range handler.dependencies.Login.Providers() {
		body.Items = append(body.Items, adminapi.OIDCProvider{Id: provider.ID, Name: provider.Name})
	}
	ctx.JSON(nethttp.StatusOK, body)
}

func (handler *LoginHandler) Start(ctx *gin.Context) {
	sessionHash, ok := anonymousSession(ctx)
	if !ok {
		return
	}
	address, err := handler.dependencies.Login.Start(ctx.Request.Context(), ctx.Param("provider"), sessionHash)
	if err != nil {
		handler.fail(ctx, err)
		return
	}
	ctx.Header("Cache-Control", "no-store")
	ctx.JSON(nethttp.StatusOK, adminapi.OIDCStart{AuthorizationUrl: address})
}

func (handler *LoginHandler) Callback(ctx *gin.Context) {
	sessionHash, ok := anonymousSession(ctx)
	if !ok {
		return
	}
	var request adminapi.OIDCCallbackRequest
	if !readBody(ctx, &request) {
		return
	}
	result, err := handler.dependencies.Login.Complete(ctx.Request.Context(), application.CompleteCommand{
		Provider: ctx.Param("provider"), Code: request.Code, State: request.State, SessionHash: sessionHash,
		RequestID: platformmiddleware.RequestIDFromContext(ctx.Request.Context()),
	})
	if err != nil {
		if errors.Is(err, application.ErrInvalidLogin) || errors.Is(err, application.ErrNoAccount) {
			handler.dependencies.OnRefused()
		}
		handler.fail(ctx, err)
		return
	}
	handler.dependencies.WriteCookie(ctx, result.SessionToken)
	ctx.Header("Cache-Control", "no-store")
	if result.ChallengeID != "" {
		ctx.JSON(nethttp.StatusAccepted, adminapi.LoginMFAPendingResponse{
			ChallengeId: result.ChallengeID, CsrfToken: result.CSRFToken, Status: adminapi.LoginMFAPendingResponseStatusMfaPending,
		})
		return
	}
	ctx.JSON(nethttp.StatusOK, adminapi.LoginAuthenticatedResponse{
		CsrfToken: result.CSRFToken, Status: adminapi.LoginAuthenticatedResponseStatusAuthenticated,
	})
}

// fail logs what an operator has to fix. The causes hold no codes, tokens or addresses.
func (handler *LoginHandler) fail(ctx *gin.Context, err error) {
	if errors.Is(err, ports.ErrProviderUnavailable) || errors.Is(err, ports.ErrRejected) {
		handler.dependencies.Logger.WarnContext(ctx.Request.Context(), "oidc sign-in failed",
			slog.String("provider", ctx.Param("provider")), slog.String("error", err.Error()))
	}
	writeServiceError(ctx, err)
}

func anonymousSession(ctx *gin.Context) ([32]byte, bool) {
	session, ok := platformmiddleware.SessionFromContext(ctx.Request.Context())
	if !ok || session.State != identitydomain.SessionStateAnonymous {
		writeProblem(ctx, nethttp.StatusUnauthorized, "authentication_required", "An anonymous session is required.", nil)
		return [32]byte{}, false
	}
	return [32]byte(session.TokenHash), true
}
