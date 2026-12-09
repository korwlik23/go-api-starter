package http

import (
	"context"
	"errors"
	nethttp "net/http"

	"github.com/gin-gonic/gin"
	adminapi "github.com/korwlik23/go-api-starter/internal/generated/admin"
	sessionapp "github.com/korwlik23/go-api-starter/internal/modules/identity/application/session"
	"github.com/korwlik23/go-api-starter/internal/modules/identity/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/middleware"
	"github.com/korwlik23/go-api-starter/internal/platform/response"
)

var ErrInvalidCSRFHandler = errors.New("invalid CSRF handler dependencies")

type anonymousSessionCreator interface {
	Execute(ctx context.Context) (sessionapp.CreateAnonymousResult, error)
}

type csrfReissuer interface {
	Execute(ctx context.Context, rawSessionToken string) (string, error)
}

type SessionCookieWriter func(ctx *gin.Context, token string)

type CSRFHandler struct {
	creator     anonymousSessionCreator
	reissuer    csrfReissuer
	readCookie  SessionTokenReader
	writeCookie SessionCookieWriter
}

func NewCSRFHandler(
	creator anonymousSessionCreator,
	reissuer csrfReissuer,
	readCookie SessionTokenReader,
	writeCookie SessionCookieWriter,
) (*CSRFHandler, error) {
	if creator == nil || reissuer == nil || readCookie == nil || writeCookie == nil {
		return nil, ErrInvalidCSRFHandler
	}
	return &CSRFHandler{creator: creator, reissuer: reissuer, readCookie: readCookie, writeCookie: writeCookie}, nil
}

// GetToken keeps a live session and only gives it a new CSRF token; replacing
// the cookie here would silently sign the user out after a page reload.
// Without a live session it starts an anonymous one, as before.
func (handler *CSRFHandler) GetToken(ctx *gin.Context) {
	if raw, err := handler.readCookie(ctx); err == nil && raw != "" {
		token, err := handler.reissuer.Execute(ctx.Request.Context(), raw)
		if err == nil {
			writeCSRFToken(ctx, token)
			return
		}
		if !errors.Is(err, ports.ErrSessionNotFound) {
			writeCSRFFailure(ctx, err)
			return
		}
	}

	result, err := handler.creator.Execute(ctx.Request.Context())
	if err != nil {
		writeCSRFFailure(ctx, err)
		return
	}

	handler.writeCookie(ctx, result.SessionToken)
	writeCSRFToken(ctx, result.CSRFToken)
}

func writeCSRFToken(ctx *gin.Context, token string) {
	ctx.Header("Cache-Control", "no-store")
	ctx.JSON(nethttp.StatusOK, adminapi.CSRFTokenResponse{CsrfToken: token})
}

func writeCSRFFailure(ctx *gin.Context, err error) {
	response.WriteProblem(
		ctx,
		nethttp.StatusInternalServerError,
		middleware.RequestIDFromContext(ctx.Request.Context()),
		response.NewProblem(
			"internal_error",
			"The request could not be completed.",
			nil,
			err,
		),
	)
}
