package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	identitydomain "github.com/korwlik23/go-api-starter/internal/modules/identity/domain"
	operationsapp "github.com/korwlik23/go-api-starter/internal/modules/operations/application"
	operationsdomain "github.com/korwlik23/go-api-starter/internal/modules/operations/domain"
	"github.com/korwlik23/go-api-starter/internal/platform/middleware"
	"github.com/korwlik23/go-api-starter/internal/platform/response"
)

type jobService interface {
	List(context.Context, string, int) ([]operationsdomain.Job, error)
	Enqueue(context.Context, string, string, []byte) (operationsdomain.Job, error)
	Retry(context.Context, string, string) error
}
type JobHandler struct{ service jobService }

func NewJobHandler(service jobService) (*JobHandler, error) {
	if service == nil {
		return nil, errors.New("operations: invalid job handler")
	}
	return &JobHandler{service: service}, nil
}

type enqueueRequest struct {
	Name    string          `json:"name"`
	Payload json.RawMessage `json:"payload"`
}

type jobResponse struct {
	ID        string         `json:"id"`
	Name      string         `json:"name"`
	Payload   map[string]any `json:"payload"`
	State     string         `json:"state"`
	Attempts  int            `json:"attempts"`
	LastError *string        `json:"last_error"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
}

func newJobResponse(job operationsdomain.Job) jobResponse {
	result := jobResponse{
		ID: job.ID, Name: job.Name, Payload: map[string]any{}, State: string(job.State), Attempts: job.Attempts,
		CreatedAt: job.CreatedAt.UTC(), UpdatedAt: job.UpdatedAt.UTC(),
	}
	// Jobs are stored as raw JSON; one that is not an object is shown as empty.
	var payload map[string]any
	if json.Unmarshal(job.Payload, &payload) == nil && payload != nil {
		result.Payload = payload
	}
	if job.LastError != "" {
		result.LastError = &job.LastError
	}
	return result
}

func jobResponses(jobs []operationsdomain.Job) []jobResponse {
	result := make([]jobResponse, 0, len(jobs))
	for _, job := range jobs {
		result = append(result, newJobResponse(job))
	}
	return result
}

func isJSONObject(value []byte) bool {
	var object map[string]any
	return json.Unmarshal(value, &object) == nil && object != nil
}

func (handler *JobHandler) List(ctx *gin.Context) {
	user, ok := authenticatedUserID(ctx)
	if !ok {
		writeJobProblem(ctx, http.StatusUnauthorized, nil)
		return
	}
	items, err := handler.service.List(ctx.Request.Context(), user, 50)
	if err != nil {
		writeJobError(ctx, err)
		return
	}
	ctx.Header("Cache-Control", "no-store")
	ctx.JSON(http.StatusOK, gin.H{"items": jobResponses(items)})
}
func (handler *JobHandler) Enqueue(ctx *gin.Context) {
	user, ok := authenticatedUserID(ctx)
	if !ok {
		writeJobProblem(ctx, http.StatusUnauthorized, nil)
		return
	}
	var request enqueueRequest
	if err := ctx.ShouldBindJSON(&request); err != nil || request.Name == "" || !isJSONObject(request.Payload) {
		writeJobProblem(ctx, http.StatusBadRequest, err)
		return
	}
	job, err := handler.service.Enqueue(ctx.Request.Context(), user, request.Name, request.Payload)
	if err != nil {
		writeJobError(ctx, err)
		return
	}
	ctx.JSON(http.StatusCreated, newJobResponse(job))
}
func (handler *JobHandler) Retry(ctx *gin.Context) {
	user, ok := authenticatedUserID(ctx)
	if !ok {
		writeJobProblem(ctx, http.StatusUnauthorized, nil)
		return
	}
	if err := handler.service.Retry(ctx.Request.Context(), user, ctx.Param("job_id")); err != nil {
		writeJobError(ctx, err)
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
func writeJobError(ctx *gin.Context, err error) {
	status := http.StatusBadRequest
	if errors.Is(err, operationsapp.ErrJobDenied) {
		status = http.StatusForbidden
	}
	if errors.Is(err, operationsdomain.ErrInvalidJobTransition) {
		status = http.StatusConflict
	}
	writeJobProblem(ctx, status, err)
}
func writeJobProblem(ctx *gin.Context, status int, cause error) {
	response.WriteProblem(ctx, status, middleware.RequestIDFromContext(ctx.Request.Context()), response.NewProblem("operations_job_request_failed", "The operation job request could not be completed.", nil, cause))
}
