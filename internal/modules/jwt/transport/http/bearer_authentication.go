package http

import (
	"context"
	"errors"
	"log/slog"
	nethttp "net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/korwlik23/go-api-starter/internal/modules/jwt/application"
	"github.com/korwlik23/go-api-starter/internal/modules/jwt/domain"
	platformmiddleware "github.com/korwlik23/go-api-starter/internal/platform/middleware"
	"github.com/korwlik23/go-api-starter/internal/platform/principal"
)

type tokenAuthenticator interface {
	Execute(ctx context.Context, raw string) (domain.Token, error)
}

type BearerAuthenticationConfig struct {
	// Next handles every request without an access token: cookies, and API keys
	// when that module is on.
	Next       gin.HandlerFunc
	CookieName string
	Tokens     tokenAuthenticator
	Logger     *slog.Logger
}

// NewBearerAuthentication accepts "Authorization: Bearer <token>". Like an API
// key, a token only works on routes that check a permission, and only for the
// permissions it lists.
func NewBearerAuthentication(config BearerAuthenticationConfig) (gin.HandlerFunc, error) {
	if config.Next == nil || config.Tokens == nil || config.CookieName == "" || config.Logger == nil {
		return nil, application.ErrInvalidDependencies
	}
	return func(ctx *gin.Context) {
		raw, ok := platformmiddleware.BearerToken(ctx.Request)
		if !ok || strings.Count(raw, ".") != 2 {
			config.Next(ctx)
			return
		}
		if _, err := ctx.Request.Cookie(config.CookieName); err == nil {
			writeProblem(ctx, nethttp.StatusBadRequest, "credentials_conflict", "Send either a session cookie or an access token, not both.", nil)
			return
		}
		token, err := config.Tokens.Execute(ctx.Request.Context(), raw)
		if errors.Is(err, application.ErrUnauthenticated) {
			ctx.Header("WWW-Authenticate", `Bearer realm="api", error="invalid_token"`)
			writeProblem(ctx, nethttp.StatusUnauthorized, "invalid_access_token", "The access token is not valid or has expired.", nil)
			return
		}
		if err != nil {
			config.Logger.ErrorContext(ctx.Request.Context(), "access token check failed", slog.String("error", err.Error()))
			writeProblem(ctx, nethttp.StatusInternalServerError, "access_token_check_failed", "The access token could not be checked.", err)
			return
		}
		requestContext := platformmiddleware.WithPendingPrincipal(ctx.Request.Context(), token.UserID)
		ctx.Request = ctx.Request.WithContext(principal.WithRestriction(requestContext, token.Scopes))
		ctx.Next()
	}, nil
}
