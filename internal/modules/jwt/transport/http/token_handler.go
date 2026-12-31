// Package http issues access tokens and accepts them on protected routes.
package http

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	nethttp "net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-jose/go-jose/v4"
	adminapi "github.com/korwlik23/go-api-starter/internal/generated/admin"
	identitydomain "github.com/korwlik23/go-api-starter/internal/modules/identity/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/jwt/application"
	"github.com/korwlik23/go-api-starter/internal/modules/jwt/domain"
	platformmiddleware "github.com/korwlik23/go-api-starter/internal/platform/middleware"
	"github.com/korwlik23/go-api-starter/internal/platform/principal"
	"github.com/korwlik23/go-api-starter/internal/platform/response"
)

const maximumBodyBytes = 32 << 10

type tokenIssuer interface {
	Execute(ctx context.Context, command application.IssueCommand) (application.Issued, error)
}

type TokenHandler struct {
	issue tokenIssuer
	keys  jose.JSONWebKeySet
}

func NewTokenHandler(issue tokenIssuer, keys jose.JSONWebKeySet) (*TokenHandler, error) {
	if issue == nil || len(keys.Keys) == 0 {
		return nil, application.ErrInvalidDependencies
	}
	return &TokenHandler{issue: issue, keys: keys}, nil
}

// Issue trades the session or API key of the request for an access token.
func (handler *TokenHandler) Issue(ctx *gin.Context) {
	session, ok := platformmiddleware.SessionFromContext(ctx.Request.Context())
	if !ok || session.State != identitydomain.SessionStateAuthenticated || session.UserID == nil || *session.UserID == "" {
		writeProblem(ctx, nethttp.StatusUnauthorized, "authentication_required", "Authentication is required.", nil)
		return
	}
	var request adminapi.AccessTokenRequest
	decoder := json.NewDecoder(nethttp.MaxBytesReader(ctx.Writer, ctx.Request.Body, maximumBodyBytes))
	decoder.DisallowUnknownFields()
	// The body is optional.
	if err := decoder.Decode(&request); err != nil && !errors.Is(err, io.EOF) {
		writeProblem(ctx, nethttp.StatusBadRequest, "invalid_request", "The request body is not valid.", err)
		return
	}
	command := application.IssueCommand{UserID: *session.UserID}
	command.Limit, command.Limited = principal.Restriction(ctx.Request.Context())
	if request.Scopes != nil {
		command.Requested = *request.Scopes
	}
	issued, err := handler.issue.Execute(ctx.Request.Context(), command)
	switch {
	case errors.Is(err, application.ErrScopeNotGranted):
		writeProblem(ctx, nethttp.StatusForbidden, "scope_not_granted", "A token can only carry permissions you may pass on.", err)
	case errors.Is(err, application.ErrInvalidRequest):
		writeProblem(ctx, nethttp.StatusBadRequest, "invalid_request", "The token request is not valid.", err)
	case errors.Is(err, application.ErrUnauthenticated):
		writeProblem(ctx, nethttp.StatusUnauthorized, "authentication_required", "Authentication is required.", err)
	case err != nil:
		writeProblem(ctx, nethttp.StatusInternalServerError, "token_request_failed", "The token could not be issued.", err)
	default:
		ctx.Header("Cache-Control", "no-store")
		ctx.JSON(nethttp.StatusCreated, adminapi.AccessToken{
			AccessToken: issued.Raw, TokenType: adminapi.Bearer,
			ExpiresIn: int(domain.Lifetime.Seconds()), Scopes: issued.Token.Scopes,
		})
	}
}

// Keys publishes the public keys, for services that check tokens themselves.
func (handler *TokenHandler) Keys(ctx *gin.Context) {
	ctx.Header("Cache-Control", "public, max-age=300")
	ctx.JSON(nethttp.StatusOK, handler.keys)
}

func writeProblem(ctx *gin.Context, status int, code, detail string, cause error) {
	response.WriteProblem(ctx, status, platformmiddleware.RequestIDFromContext(ctx.Request.Context()), response.NewProblem(code, detail, nil, cause))
}
