package http

import (
	"context"
	"encoding/json"
	nethttp "net/http"

	"github.com/gin-gonic/gin"
	adminapi "github.com/korwlik23/go-api-starter/internal/generated/admin"
	webhooksapp "github.com/korwlik23/go-api-starter/internal/modules/webhooks/application"
	"github.com/korwlik23/go-api-starter/internal/modules/webhooks/domain"
)

const maxBodyBytes = 16 << 10

type endpointService interface {
	List(context.Context) ([]domain.Endpoint, error)
	Create(context.Context, webhooksapp.Actor, domain.Values) (domain.Endpoint, string, error)
	Update(ctx context.Context, actor webhooksapp.Actor, id string, values domain.Values, expectedVersion int64) (domain.Endpoint, error)
	RotateSecret(ctx context.Context, actor webhooksapp.Actor, id string) (domain.Endpoint, string, error)
	Delete(ctx context.Context, actor webhooksapp.Actor, id string) error
}

type EndpointHandler struct{ service endpointService }

func NewEndpointHandler(service endpointService) (*EndpointHandler, error) {
	if service == nil {
		return nil, webhooksapp.ErrInvalidDependencies
	}
	return &EndpointHandler{service: service}, nil
}

// valuesRequest uses pointers so a missing field is refused instead of being
// read as empty, which would quietly turn an endpoint off.
type valuesRequest struct {
	URL         *string   `json:"url"`
	Description *string   `json:"description"`
	EventTypes  *[]string `json:"event_types"`
	Enabled     *bool     `json:"enabled"`
}

type updateRequest struct {
	valuesRequest
	ExpectedVersion int64 `json:"expected_version"`
}

func (handler *EndpointHandler) List(ctx *gin.Context) {
	endpoints, err := handler.service.List(ctx.Request.Context())
	if err != nil {
		writeServiceError(ctx, err)
		return
	}
	body := adminapi.WebhookListResponse{Items: make([]adminapi.Webhook, 0, len(endpoints)), EventTypes: domain.EventTypes()}
	for _, endpoint := range endpoints {
		body.Items = append(body.Items, endpointResponse(endpoint))
	}
	ctx.Header("Cache-Control", "no-store")
	ctx.JSON(nethttp.StatusOK, body)
}

func (handler *EndpointHandler) Create(ctx *gin.Context) {
	actor, ok := currentActor(ctx)
	if !ok {
		return
	}
	var request valuesRequest
	values, ok := decodeValues(ctx, &request, &request)
	if !ok {
		return
	}
	endpoint, secret, err := handler.service.Create(ctx.Request.Context(), actor, values)
	writeWithSecret(ctx, nethttp.StatusCreated, endpoint, secret, err)
}

func (handler *EndpointHandler) Update(ctx *gin.Context) {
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
	endpoint, err := handler.service.Update(ctx.Request.Context(), actor, ctx.Param("webhook_id"), values, request.ExpectedVersion)
	if err != nil {
		writeServiceError(ctx, err)
		return
	}
	ctx.JSON(nethttp.StatusOK, endpointResponse(endpoint))
}

func (handler *EndpointHandler) RotateSecret(ctx *gin.Context) {
	actor, ok := currentActor(ctx)
	if !ok {
		return
	}
	endpoint, secret, err := handler.service.RotateSecret(ctx.Request.Context(), actor, ctx.Param("webhook_id"))
	writeWithSecret(ctx, nethttp.StatusOK, endpoint, secret, err)
}

func (handler *EndpointHandler) Delete(ctx *gin.Context) {
	actor, ok := currentActor(ctx)
	if !ok {
		return
	}
	if err := handler.service.Delete(ctx.Request.Context(), actor, ctx.Param("webhook_id")); err != nil {
		writeServiceError(ctx, err)
		return
	}
	ctx.Status(nethttp.StatusNoContent)
}

func decodeValues(ctx *gin.Context, target any, fields *valuesRequest) (domain.Values, bool) {
	decoder := json.NewDecoder(nethttp.MaxBytesReader(ctx.Writer, ctx.Request.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeInvalidBody(ctx, err)
		return domain.Values{}, false
	}
	if fields.URL == nil || fields.Description == nil || fields.EventTypes == nil || fields.Enabled == nil {
		writeInvalidBody(ctx, nil)
		return domain.Values{}, false
	}
	return domain.Values{
		URL: *fields.URL, Description: *fields.Description, Events: *fields.EventTypes, Enabled: *fields.Enabled,
	}, true
}

func writeWithSecret(ctx *gin.Context, status int, endpoint domain.Endpoint, secret string, err error) {
	if err != nil {
		writeServiceError(ctx, err)
		return
	}
	ctx.Header("Cache-Control", "no-store")
	ctx.JSON(status, adminapi.WebhookWithSecret{Webhook: endpointResponse(endpoint), Secret: secret})
}

func endpointResponse(endpoint domain.Endpoint) adminapi.Webhook {
	return adminapi.Webhook{
		Id: endpoint.ID, Url: endpoint.URL, Description: endpoint.Description, EventTypes: endpoint.Events,
		Enabled: endpoint.Enabled, ConsecutiveFailures: endpoint.ConsecutiveFailures, AutoDisabledAt: endpoint.AutoDisabledAt,
		Version: endpoint.Version, CreatedAt: endpoint.CreatedAt.UTC(), UpdatedAt: endpoint.UpdatedAt.UTC(),
	}
}

var _ endpointService = (*webhooksapp.ManageEndpoints)(nil)
