package http

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	adminapi "github.com/korwlik23/go-api-starter/internal/generated/admin"
	identityapp "github.com/korwlik23/go-api-starter/internal/modules/identity/application"
	identitydomain "github.com/korwlik23/go-api-starter/internal/modules/identity/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/identity/ports"
	platformmiddleware "github.com/korwlik23/go-api-starter/internal/platform/middleware"
)

var ErrInvalidAdminUserLifecycleHandler = errors.New("invalid admin user lifecycle handler")

type adminUserLifecycleExecutor interface {
	Create(context.Context, identityapp.CreateAdminUserCommand) (ports.AdminUserDetail, error)
	Update(context.Context, identityapp.UpdateAdminUserCommand) (ports.AdminUserDetail, error)
	RequestPasswordReset(context.Context, identityapp.RequestAdminUserPasswordResetCommand) error
}

type AdminUserLifecycleHandler struct{ service adminUserLifecycleExecutor }

func NewAdminUserLifecycleHandler(service adminUserLifecycleExecutor) (*AdminUserLifecycleHandler, error) {
	if service == nil {
		return nil, ErrInvalidAdminUserLifecycleHandler
	}
	return &AdminUserLifecycleHandler{service: service}, nil
}

func (handler *AdminUserLifecycleHandler) Create(ctx *gin.Context) {
	actor, ok := authenticatedAdminUser(ctx)
	if !ok {
		return
	}
	var request adminapi.AdminUserCreateRequest
	if err := decodeAdminUserJSON(ctx, &request); err != nil {
		writeAdminUserProblem(ctx, http.StatusBadRequest, "invalid_request", "The user creation request is invalid.", err)
		return
	}
	detail, err := handler.service.Create(ctx.Request.Context(), identityapp.CreateAdminUserCommand{
		ActorUserID: actor, RequestID: platformmiddleware.RequestIDFromContext(ctx.Request.Context()),
		Email: string(request.Email), DisplayName: request.DisplayName,
		Timezone: request.Timezone, PreferredLocale: request.PreferredLocale,
	})
	if err != nil {
		writeAdminUserLifecycleError(ctx, err, "The user could not be created.")
		return
	}
	writeAdminUserLifecycleDetail(ctx, http.StatusCreated, detail, "The user could not be created.")
}

func (handler *AdminUserLifecycleHandler) Update(ctx *gin.Context) {
	actor, ok := authenticatedAdminUser(ctx)
	if !ok {
		return
	}
	userID := strings.TrimSpace(ctx.Param("user_id"))
	if userID == "" {
		writeAdminUserProblem(ctx, http.StatusBadRequest, "invalid_request", "The user_id path parameter is required.", nil)
		return
	}
	var request adminapi.AdminUserUpdateRequest
	if err := decodeAdminUserJSON(ctx, &request); err != nil || request.ExpectedVersion < 1 ||
		request.ExpectedProfileVersion < 1 || !request.Status.Valid() {
		writeAdminUserProblem(ctx, http.StatusBadRequest, "invalid_request", "The user update request is invalid.", err)
		return
	}
	detail, err := handler.service.Update(ctx.Request.Context(), identityapp.UpdateAdminUserCommand{
		ActorUserID: actor, RequestID: platformmiddleware.RequestIDFromContext(ctx.Request.Context()),
		UserID: userID, ExpectedVersion: int64(request.ExpectedVersion),
		ExpectedProfileVersion: int64(request.ExpectedProfileVersion),
		Status:                 identitydomain.UserStatus(request.Status), DisplayName: request.DisplayName,
		Timezone: request.Timezone, PreferredLocale: request.PreferredLocale,
	})
	if err != nil {
		writeAdminUserLifecycleError(ctx, err, "The user could not be updated.")
		return
	}
	writeAdminUserLifecycleDetail(ctx, http.StatusOK, detail, "The user could not be updated.")
}

func (handler *AdminUserLifecycleHandler) RequestPasswordReset(ctx *gin.Context) {
	actor, ok := authenticatedAdminUser(ctx)
	if !ok {
		return
	}
	userID := strings.TrimSpace(ctx.Param("user_id"))
	if userID == "" {
		writeAdminUserProblem(ctx, http.StatusBadRequest, "invalid_request", "The user_id path parameter is required.", nil)
		return
	}
	if err := handler.service.RequestPasswordReset(ctx.Request.Context(), identityapp.RequestAdminUserPasswordResetCommand{
		ActorUserID: actor, RequestID: platformmiddleware.RequestIDFromContext(ctx.Request.Context()), UserID: userID,
	}); err != nil {
		writeAdminUserLifecycleError(ctx, err, "The password reset could not be requested.")
		return
	}
	ctx.Header("Cache-Control", "no-store")
	ctx.JSON(http.StatusAccepted, adminapi.RecoveryAcceptedResponse{
		Status: adminapi.RecoveryAcceptedResponseStatus("accepted"),
	})
}

func writeAdminUserLifecycleDetail(ctx *gin.Context, status int, detail ports.AdminUserDetail, message string) {
	response, err := adminUserDetailResponse(detail)
	if err != nil {
		writeAdminUserProblem(ctx, http.StatusInternalServerError, "internal_error", message, err)
		return
	}
	ctx.Header("Cache-Control", "no-store")
	ctx.JSON(status, response)
}

func writeAdminUserLifecycleError(ctx *gin.Context, err error, message string) {
	switch {
	case errors.Is(err, identityapp.ErrAdminUserLifecycleDenied), errors.Is(err, identityapp.ErrAdminUserDenied):
		writeAdminUserProblem(ctx, http.StatusForbidden, "permission_denied", "Permission is required.", nil)
	case errors.Is(err, identityapp.ErrInvalidAdminUserLifecycleCommand):
		writeAdminUserProblem(ctx, http.StatusUnprocessableEntity, "validation_failed", "The user details are invalid.", nil)
	case errors.Is(err, ports.ErrUserNotFound):
		writeAdminUserProblem(ctx, http.StatusNotFound, "not_found", "The user was not found.", nil)
	case errors.Is(err, identityapp.ErrAdminUserEmailConflict), errors.Is(err, identityapp.ErrAdminUserPasswordResetConflict), errors.Is(err, ports.ErrAdminUserConflict), errors.Is(err, ports.ErrAdminUserPasswordResetNotAllowed):
		writeAdminUserProblem(ctx, http.StatusConflict, "conflict", "The user changed or the requested action is unavailable.", nil)
	default:
		writeAdminUserProblem(ctx, http.StatusInternalServerError, "internal_error", message, err)
	}
}

var _ adminUserLifecycleExecutor = (*identityapp.AdminUserLifecycleService)(nil)
