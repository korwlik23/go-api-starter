package http

import (
	"context"
	"encoding/json"
	"errors"
	nethttp "net/http"
	"time"

	"github.com/gin-gonic/gin"
	adminapi "github.com/korwlik23/go-api-starter/internal/generated/admin"
	apikeysapp "github.com/korwlik23/go-api-starter/internal/modules/api_keys/application"
	"github.com/korwlik23/go-api-starter/internal/modules/api_keys/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/api_keys/ports"
	identitydomain "github.com/korwlik23/go-api-starter/internal/modules/identity/domain"
	platformmiddleware "github.com/korwlik23/go-api-starter/internal/platform/middleware"
	"github.com/korwlik23/go-api-starter/internal/platform/principal"
	"github.com/korwlik23/go-api-starter/internal/platform/response"
)

const maxCreateBodyBytes = 16 << 10

type (
	keyCreator interface {
		Execute(context.Context, apikeysapp.CreateKeyCommand) (apikeysapp.CreatedKey, error)
	}
	keyLister interface {
		Execute(ctx context.Context, accountID, ownerUserID string) ([]domain.APIKey, error)
	}
	keyRevoker interface {
		Execute(context.Context, apikeysapp.RevokeKeyCommand) (domain.APIKey, error)
	}
)

type HandlerDependencies struct {
	Create   keyCreator
	List     keyLister
	Revoke   keyRevoker
	Accounts apikeysapp.Owners
}

// Handler serves the self-service key routes. They are for people only: a
// request authenticated by an API key is refused here even if a scope
// somehow allowed it.
type Handler struct{ dependencies HandlerDependencies }

func NewHandler(dependencies HandlerDependencies) (*Handler, error) {
	if dependencies.Create == nil || dependencies.List == nil || dependencies.Revoke == nil || dependencies.Accounts == nil {
		return nil, apikeysapp.ErrInvalidDependencies
	}
	return &Handler{dependencies: dependencies}, nil
}

func (handler *Handler) List(ctx *gin.Context) {
	userID, accountID, ok := handler.caller(ctx)
	if !ok {
		return
	}
	keys, err := handler.dependencies.List.Execute(ctx.Request.Context(), accountID, userID)
	if err != nil {
		writeServiceError(ctx, err)
		return
	}
	body := adminapi.APIKeyListResponse{Items: make([]adminapi.APIKey, 0, len(keys))}
	for _, key := range keys {
		body.Items = append(body.Items, keyResponse(key))
	}
	ctx.Header("Cache-Control", "no-store")
	ctx.JSON(nethttp.StatusOK, body)
}

func (handler *Handler) Create(ctx *gin.Context) {
	userID, accountID, ok := handler.caller(ctx)
	if !ok {
		return
	}
	var request adminapi.APIKeyCreateRequest
	decoder := json.NewDecoder(nethttp.MaxBytesReader(ctx.Writer, ctx.Request.Body, maxCreateBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		writeProblem(ctx, nethttp.StatusBadRequest, "invalid_request", "The request body is not valid.", err)
		return
	}
	created, err := handler.dependencies.Create.Execute(ctx.Request.Context(), apikeysapp.CreateKeyCommand{
		AccountID: accountID, ActorUserID: userID, Name: request.Name, Scopes: request.Scopes, ExpiresAt: request.ExpiresAt,
		RequestID: platformmiddleware.RequestIDFromContext(ctx.Request.Context()),
	})
	if err != nil {
		writeServiceError(ctx, err)
		return
	}
	ctx.Header("Cache-Control", "no-store")
	ctx.JSON(nethttp.StatusCreated, adminapi.CreatedAPIKey{Key: keyResponse(created.Key), Token: created.Token})
}

func (handler *Handler) Revoke(ctx *gin.Context) {
	userID, accountID, ok := handler.caller(ctx)
	if !ok {
		return
	}
	revoked, err := handler.dependencies.Revoke.Execute(ctx.Request.Context(), apikeysapp.RevokeKeyCommand{
		AccountID: accountID, ActorUserID: userID, KeyID: ctx.Param("key_id"),
		RequestID: platformmiddleware.RequestIDFromContext(ctx.Request.Context()),
	})
	if err != nil {
		writeServiceError(ctx, err)
		return
	}
	ctx.JSON(nethttp.StatusOK, keyResponse(revoked))
}

func (handler *Handler) caller(ctx *gin.Context) (string, string, bool) {
	if _, restricted := principal.Restriction(ctx.Request.Context()); restricted {
		writeProblem(ctx, nethttp.StatusForbidden, "permission_denied", "API keys cannot manage API keys.", nil)
		return "", "", false
	}
	session, ok := platformmiddleware.SessionFromContext(ctx.Request.Context())
	if !ok || session.State != identitydomain.SessionStateAuthenticated || session.UserID == nil || *session.UserID == "" {
		writeProblem(ctx, nethttp.StatusUnauthorized, "authentication_required", "Authentication is required.", nil)
		return "", "", false
	}
	accountID, active, err := handler.dependencies.Accounts.CurrentAccount(ctx.Request.Context(), *session.UserID)
	if err != nil || !active || accountID == "" {
		writeProblem(ctx, nethttp.StatusForbidden, "permission_denied", "Permission is required.", err)
		return "", "", false
	}
	return *session.UserID, accountID, true
}

func keyResponse(key domain.APIKey) adminapi.APIKey {
	return adminapi.APIKey{
		Id: key.ID, Name: key.Name, Prefix: key.Prefix, Scopes: key.Scopes,
		CreatedAt: key.CreatedAt.UTC(), ExpiresAt: utc(key.ExpiresAt), RevokedAt: utc(key.RevokedAt), LastUsedAt: utc(key.LastUsedAt),
	}
}

func utc(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	converted := value.UTC()
	return &converted
}

func writeServiceError(ctx *gin.Context, err error) {
	switch {
	case errors.Is(err, apikeysapp.ErrScopeNotGranted):
		writeProblem(ctx, nethttp.StatusForbidden, "scope_not_granted", "A key can only carry permissions you hold.", err)
	case errors.Is(err, domain.ErrInvalidKey), errors.Is(err, apikeysapp.ErrInvalidRequest):
		writeProblem(ctx, nethttp.StatusBadRequest, "invalid_request", "The API key request is not valid.", err)
	case errors.Is(err, ports.ErrNotFound):
		writeProblem(ctx, nethttp.StatusNotFound, "not_found", "The API key was not found.", err)
	default:
		writeProblem(ctx, nethttp.StatusInternalServerError, "api_keys_request_failed", "The API key request could not be completed.", err)
	}
}

func writeProblem(ctx *gin.Context, status int, code, detail string, cause error) {
	response.WriteProblem(ctx, status, platformmiddleware.RequestIDFromContext(ctx.Request.Context()), response.NewProblem(code, detail, nil, cause))
}
