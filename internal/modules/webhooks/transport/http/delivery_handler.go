package http

import (
	"context"
	nethttp "net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	adminapi "github.com/korwlik23/go-api-starter/internal/generated/admin"
	webhooksapp "github.com/korwlik23/go-api-starter/internal/modules/webhooks/application"
	"github.com/korwlik23/go-api-starter/internal/modules/webhooks/domain"
)

type deliveryLister interface {
	Execute(ctx context.Context, endpointID string, limit int) ([]domain.Delivery, error)
}

type testSender interface {
	Execute(ctx context.Context, endpointID string) (domain.Delivery, error)
}

type DeliveryHandler struct {
	list deliveryLister
	test testSender
}

func NewDeliveryHandler(list deliveryLister, test testSender) (*DeliveryHandler, error) {
	if list == nil || test == nil {
		return nil, webhooksapp.ErrInvalidDependencies
	}
	return &DeliveryHandler{list: list, test: test}, nil
}

func (handler *DeliveryHandler) List(ctx *gin.Context) {
	limit := webhooksapp.DefaultDeliveryLimit
	if value, given := ctx.GetQuery("limit"); given {
		parsed, err := strconv.Atoi(value)
		if err != nil {
			writeServiceError(ctx, webhooksapp.ErrInvalidRequest)
			return
		}
		limit = parsed
	}
	deliveries, err := handler.list.Execute(ctx.Request.Context(), ctx.Param("webhook_id"), limit)
	if err != nil {
		writeServiceError(ctx, err)
		return
	}
	body := adminapi.WebhookDeliveryListResponse{Items: make([]adminapi.WebhookDelivery, 0, len(deliveries))}
	for _, delivery := range deliveries {
		body.Items = append(body.Items, deliveryResponse(delivery))
	}
	ctx.Header("Cache-Control", "no-store")
	ctx.JSON(nethttp.StatusOK, body)
}

func (handler *DeliveryHandler) Test(ctx *gin.Context) {
	delivery, err := handler.test.Execute(ctx.Request.Context(), ctx.Param("webhook_id"))
	if err != nil {
		writeServiceError(ctx, err)
		return
	}
	ctx.JSON(nethttp.StatusAccepted, deliveryResponse(delivery))
}

func deliveryResponse(delivery domain.Delivery) adminapi.WebhookDelivery {
	result := adminapi.WebhookDelivery{
		Id: delivery.ID, EventId: delivery.EventID, EventType: delivery.EventType,
		State: adminapi.WebhookDeliveryState(delivery.State), Attempts: delivery.Attempts, CreatedAt: delivery.CreatedAt.UTC(),
	}
	if delivery.State == domain.DeliveryPending {
		next := delivery.NextAttemptAt.UTC()
		result.NextAttemptAt = &next
	}
	last := delivery.Last
	if last.At.IsZero() {
		return result
	}
	at, latency := last.At.UTC(), last.Latency.Milliseconds()
	result.LastAttemptAt, result.LatencyMs, result.ResponseBody = &at, &latency, &last.ResponseBody
	if last.StatusCode != 0 {
		result.StatusCode = &last.StatusCode
	}
	if last.Failure != domain.FailureNone {
		failure := adminapi.WebhookDeliveryFailure(last.Failure)
		result.Failure = &failure
	}
	return result
}

var (
	_ deliveryLister = (*webhooksapp.ListDeliveries)(nil)
	_ testSender     = (*webhooksapp.QueueTestEvent)(nil)
)
