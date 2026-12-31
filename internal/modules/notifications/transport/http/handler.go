package http

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	identitydomain "github.com/korwlik23/go-api-starter/internal/modules/identity/domain"
	notificationsdomain "github.com/korwlik23/go-api-starter/internal/modules/notifications/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/notifications/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/middleware"
	"github.com/korwlik23/go-api-starter/internal/platform/response"
)

type service interface {
	List(context.Context, string, int) ([]notificationsdomain.Notification, error)
	MarkRead(context.Context, string, string) error
	MarkAllRead(context.Context, string) error
}

type Handler struct{ service service }

func NewHandler(service service) (*Handler, error) {
	if service == nil {
		return nil, errors.New("notifications: invalid handler")
	}
	return &Handler{service: service}, nil
}

type notificationResponse struct {
	ID        string     `json:"id"`
	UserID    string     `json:"user_id"`
	Title     string     `json:"title"`
	Body      string     `json:"body"`
	Kind      string     `json:"kind"`
	ReadAt    *time.Time `json:"read_at"`
	CreatedAt time.Time  `json:"created_at"`
}

func notificationResponses(items []notificationsdomain.Notification) []notificationResponse {
	result := make([]notificationResponse, 0, len(items))
	for _, item := range items {
		result = append(result, notificationResponse{
			ID: item.ID, UserID: item.UserID, Title: item.Title, Body: item.Body, Kind: item.Kind, ReadAt: item.ReadAt, CreatedAt: item.CreatedAt.UTC(),
		})
	}
	return result
}

func (handler *Handler) List(ctx *gin.Context) {
	userID, ok := authenticatedUserID(ctx)
	if !ok {
		writeProblem(ctx, http.StatusUnauthorized, nil)
		return
	}
	items, err := handler.service.List(ctx.Request.Context(), userID, 50)
	if err != nil {
		writeServiceError(ctx, err)
		return
	}
	ctx.Header("Cache-Control", "no-store")
	ctx.JSON(http.StatusOK, gin.H{"items": notificationResponses(items)})
}

func (handler *Handler) MarkRead(ctx *gin.Context) {
	userID, ok := authenticatedUserID(ctx)
	if !ok {
		writeProblem(ctx, http.StatusUnauthorized, nil)
		return
	}
	if err := handler.service.MarkRead(ctx.Request.Context(), userID, ctx.Param("notification_id")); err != nil {
		writeServiceError(ctx, err)
		return
	}
	ctx.Status(http.StatusNoContent)
}

func (handler *Handler) MarkAllRead(ctx *gin.Context) {
	userID, ok := authenticatedUserID(ctx)
	if !ok {
		writeProblem(ctx, http.StatusUnauthorized, nil)
		return
	}
	if err := handler.service.MarkAllRead(ctx.Request.Context(), userID); err != nil {
		writeServiceError(ctx, err)
		return
	}
	ctx.Status(http.StatusNoContent)
}

func authenticatedUserID(ctx *gin.Context) (string, bool) {
	session, ok := middleware.SessionFromContext(ctx.Request.Context())
	if !ok || session.State != identitydomain.SessionStateAuthenticated || session.UserID == nil || *session.UserID == "" {
		return "", false
	}
	return *session.UserID, true
}

func writeServiceError(ctx *gin.Context, err error) {
	status := http.StatusBadRequest
	if errors.Is(err, ports.ErrNotFound) || errors.Is(err, notificationsdomain.ErrInvalidNotification) {
		status = http.StatusNotFound
	}
	writeProblem(ctx, status, err)
}

func writeProblem(ctx *gin.Context, status int, cause error) {
	response.WriteProblem(ctx, status, middleware.RequestIDFromContext(ctx.Request.Context()), response.NewProblem("notifications_request_failed", "The notifications request could not be completed.", nil, cause))
}
