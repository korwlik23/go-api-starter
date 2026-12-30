package http

import (
	"context"
	"encoding/json"
	"errors"
	nethttp "net/http"

	"github.com/gin-gonic/gin"
	adminapi "github.com/korwlik23/go-api-starter/internal/generated/admin"
	flagsapp "github.com/korwlik23/go-api-starter/internal/modules/feature_flags/application"
	"github.com/korwlik23/go-api-starter/internal/modules/feature_flags/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/feature_flags/ports"
	identitydomain "github.com/korwlik23/go-api-starter/internal/modules/identity/domain"
	platformmiddleware "github.com/korwlik23/go-api-starter/internal/platform/middleware"
	"github.com/korwlik23/go-api-starter/internal/platform/response"
)

const maxBodyBytes = 8 << 10

type service interface {
	List(context.Context) ([]domain.Flag, error)
	ListPublic(context.Context) ([]domain.Flag, error)
	Evaluate(ctx context.Context, userID string) (map[string]bool, error)
	Create(ctx context.Context, actor flagsapp.Actor, key string, values domain.Values) (domain.Flag, error)
	Update(ctx context.Context, actor flagsapp.Actor, key string, values domain.Values, expectedVersion int64) (domain.Flag, error)
	Delete(ctx context.Context, actor flagsapp.Actor, key string) error
}

type Handler struct{ service service }

func NewHandler(service service) (*Handler, error) {
	if service == nil {
		return nil, flagsapp.ErrInvalidDependencies
	}
	return &Handler{service: service}, nil
}

// valuesRequest uses pointers so a missing field is refused instead of being
// read as false or zero, which would quietly switch a flag off.
type valuesRequest struct {
	Description       *string `json:"description"`
	Enabled           *bool   `json:"enabled"`
	RolloutPercentage *int    `json:"rollout_percentage"`
	Public            *bool   `json:"public"`
}

type createRequest struct {
	Key string `json:"key"`
	valuesRequest
}

type updateRequest struct {
	valuesRequest
	ExpectedVersion int64 `json:"expected_version"`
}

func (request valuesRequest) values() (domain.Values, bool) {
	if request.Description == nil || request.Enabled == nil || request.RolloutPercentage == nil || request.Public == nil {
		return domain.Values{}, false
	}
	return domain.Values{
		Description: *request.Description, Enabled: *request.Enabled,
		RolloutPercentage: *request.RolloutPercentage, Public: *request.Public,
	}, true
}

func (handler *Handler) List(ctx *gin.Context) {
	flags, err := handler.service.List(ctx.Request.Context())
	if err != nil {
		writeServiceError(ctx, err)
		return
	}
	body := adminapi.FeatureFlagListResponse{Items: make([]adminapi.FeatureFlag, 0, len(flags))}
	for _, flag := range flags {
		body.Items = append(body.Items, flagResponse(flag))
	}
	ctx.Header("Cache-Control", "no-store")
	ctx.JSON(nethttp.StatusOK, body)
}

func (handler *Handler) Create(ctx *gin.Context) {
	actor, ok := currentActor(ctx)
	if !ok {
		return
	}
	var request createRequest
	values, ok := decodeValues(ctx, &request, &request.valuesRequest)
	if !ok {
		return
	}
	flag, err := handler.service.Create(ctx.Request.Context(), actor, request.Key, values)
	if err != nil {
		writeServiceError(ctx, err)
		return
	}
	ctx.JSON(nethttp.StatusCreated, flagResponse(flag))
}

func (handler *Handler) Update(ctx *gin.Context) {
	actor, ok := currentActor(ctx)
	if !ok {
		return
	}
	var request updateRequest
	values, ok := decodeValues(ctx, &request, &request.valuesRequest)
	if !ok {
		return
	}
	if request.ExpectedVersion < 1 {
		writeInvalidBody(ctx, nil)
		return
	}
	flag, err := handler.service.Update(ctx.Request.Context(), actor, ctx.Param("flag_key"), values, request.ExpectedVersion)
	if err != nil {
		writeServiceError(ctx, err)
		return
	}
	ctx.JSON(nethttp.StatusOK, flagResponse(flag))
}

func (handler *Handler) Delete(ctx *gin.Context) {
	actor, ok := currentActor(ctx)
	if !ok {
		return
	}
	if err := handler.service.Delete(ctx.Request.Context(), actor, ctx.Param("flag_key")); err != nil {
		writeServiceError(ctx, err)
		return
	}
	ctx.Status(nethttp.StatusNoContent)
}

// Evaluate returns every flag as decided for the caller, without the flag
// settings themselves.
func (handler *Handler) Evaluate(ctx *gin.Context) {
	actor, ok := currentActor(ctx)
	if !ok {
		return
	}
	decisions, err := handler.service.Evaluate(ctx.Request.Context(), actor.UserID)
	if err != nil {
		writeServiceError(ctx, err)
		return
	}
	ctx.Header("Cache-Control", "no-store")
	ctx.JSON(nethttp.StatusOK, adminapi.EvaluatedFeatureFlags{Flags: decisions})
}

func currentActor(ctx *gin.Context) (flagsapp.Actor, bool) {
	session, ok := platformmiddleware.SessionFromContext(ctx.Request.Context())
	if !ok || session.State != identitydomain.SessionStateAuthenticated || session.UserID == nil || *session.UserID == "" {
		writeProblem(ctx, nethttp.StatusUnauthorized, "authentication_required", "Authentication is required.", nil)
		return flagsapp.Actor{}, false
	}
	return flagsapp.Actor{UserID: *session.UserID, RequestID: platformmiddleware.RequestIDFromContext(ctx.Request.Context())}, true
}

func decodeValues(ctx *gin.Context, target any, fields *valuesRequest) (domain.Values, bool) {
	decoder := json.NewDecoder(nethttp.MaxBytesReader(ctx.Writer, ctx.Request.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeInvalidBody(ctx, err)
		return domain.Values{}, false
	}
	values, complete := fields.values()
	if !complete {
		writeInvalidBody(ctx, nil)
	}
	return values, complete
}

func flagResponse(flag domain.Flag) adminapi.FeatureFlag {
	return adminapi.FeatureFlag{
		Key: flag.Key, Description: flag.Description, Enabled: flag.Enabled,
		RolloutPercentage: flag.RolloutPercentage, Public: flag.Public,
		Version: flag.Version, UpdatedAt: flag.UpdatedAt.UTC(),
	}
}

func writeServiceError(ctx *gin.Context, err error) {
	switch {
	case errors.Is(err, domain.ErrInvalidFlag), errors.Is(err, flagsapp.ErrInvalidRequest):
		writeProblem(ctx, nethttp.StatusBadRequest, "invalid_request", "The feature flag is not valid.", err)
	case errors.Is(err, ports.ErrNotFound):
		writeProblem(ctx, nethttp.StatusNotFound, "not_found", "The feature flag was not found.", err)
	case errors.Is(err, ports.ErrKeyTaken):
		writeProblem(ctx, nethttp.StatusConflict, "flag_key_taken", "A feature flag with this key already exists.", err)
	case errors.Is(err, domain.ErrVersionConflict):
		writeProblem(ctx, nethttp.StatusConflict, "version_conflict", "The feature flag was changed by someone else.", err)
	default:
		writeProblem(ctx, nethttp.StatusInternalServerError, "feature_flags_request_failed", "The feature flag request could not be completed.", err)
	}
}

func writeInvalidBody(ctx *gin.Context, cause error) {
	writeProblem(ctx, nethttp.StatusBadRequest, "invalid_request", "The request body is not valid.", cause)
}

func writeProblem(ctx *gin.Context, status int, code, detail string, cause error) {
	response.WriteProblem(ctx, status, platformmiddleware.RequestIDFromContext(ctx.Request.Context()), response.NewProblem(code, detail, nil, cause))
}

var _ service = (*flagsapp.Service)(nil)
