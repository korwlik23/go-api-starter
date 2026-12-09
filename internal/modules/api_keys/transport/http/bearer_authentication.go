package http

import (
	"context"
	"errors"
	"log/slog"
	nethttp "net/http"
	"strings"

	"github.com/gin-gonic/gin"
	apikeysapp "github.com/korwlik23/go-api-starter/internal/modules/api_keys/application"
	platformmiddleware "github.com/korwlik23/go-api-starter/internal/platform/middleware"
	"github.com/korwlik23/go-api-starter/internal/platform/principal"
	"github.com/korwlik23/go-api-starter/internal/platform/response"
)

var ErrInvalidBearerAuthentication = errors.New("api_keys: invalid bearer authentication")

type keyAuthenticator interface {
	Execute(ctx context.Context, rawToken string) (apikeysapp.Principal, error)
}

type BearerAuthenticationConfig struct {
	// Sessions is the regular cookie authentication; it handles every
	// request that does not carry a bearer token.
	Sessions   gin.HandlerFunc
	CookieName string
	Keys       keyAuthenticator
	Logger     *slog.Logger
}

// NewBearerAuthentication wraps session authentication so a request may
// instead present "Authorization: Bearer ak_...". A valid key becomes a
// pending principal limited to the key's scopes; only permission-guarded
// routes promote it (see platformmiddleware.WithPendingPrincipal).
func NewBearerAuthentication(config BearerAuthenticationConfig) (gin.HandlerFunc, error) {
	if config.Sessions == nil || config.Keys == nil || strings.TrimSpace(config.CookieName) == "" {
		return nil, ErrInvalidBearerAuthentication
	}
	logger := config.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return func(ctx *gin.Context) {
		token, ok := platformmiddleware.BearerToken(ctx.Request)
		if !ok {
			config.Sessions(ctx)
			return
		}
		// One request, one identity: a browser session plus a key is refused
		// rather than guessing which one the caller meant.
		if _, err := ctx.Request.Cookie(config.CookieName); err == nil {
			writeBearerProblem(ctx, nethttp.StatusBadRequest, "credentials_conflict", "Send either a session cookie or an API key, not both.", nil)
			return
		}
		key, err := config.Keys.Execute(ctx.Request.Context(), token)
		if errors.Is(err, apikeysapp.ErrUnauthenticated) {
			ctx.Header("WWW-Authenticate", `Bearer realm="api"`)
			writeBearerProblem(ctx, nethttp.StatusUnauthorized, "invalid_api_key", "The API key is not valid.", nil)
			return
		}
		if err != nil {
			logger.ErrorContext(ctx.Request.Context(), "api key lookup failed", slog.String("error", err.Error()))
			writeBearerProblem(ctx, nethttp.StatusInternalServerError, "api_key_lookup_failed", "The API key could not be checked.", err)
			return
		}
		requestContext := platformmiddleware.WithPendingPrincipal(ctx.Request.Context(), key.OwnerUserID)
		requestContext = principal.WithRestriction(requestContext, key.Scopes)
		ctx.Request = ctx.Request.WithContext(requestContext)
		ctx.Next()
	}, nil
}

func writeBearerProblem(ctx *gin.Context, status int, code, detail string, cause error) {
	response.WriteProblem(ctx, status, platformmiddleware.RequestIDFromContext(ctx.Request.Context()), response.NewProblem(code, detail, nil, cause))
}
