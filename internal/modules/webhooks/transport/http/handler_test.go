package http

import (
	"context"
	"encoding/json"
	"errors"
	nethttp "net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	webhooksapp "github.com/korwlik23/go-api-starter/internal/modules/webhooks/application"
	"github.com/korwlik23/go-api-starter/internal/modules/webhooks/domain"
	"github.com/korwlik23/go-api-starter/internal/modules/webhooks/ports"
	platformmiddleware "github.com/korwlik23/go-api-starter/internal/platform/middleware"
	"github.com/stretchr/testify/require"
)

const signingSecret = "shown-once"

type stub struct {
	err     error
	actor   webhooksapp.Actor
	id      string
	values  domain.Values
	version int64
	limit   int
}

var stored = domain.Endpoint{
	ID: "endpoint", Version: 3, ConsecutiveFailures: 2,
	Values: domain.Values{URL: "https://hooks.example.com", Events: []string{"content.published"}, Enabled: true},
	Secret: domain.SealedSecret{KeyVersion: 7, Nonce: []byte("nonce"), Ciphertext: []byte("sealed")},
}

func (s *stub) List(context.Context) ([]domain.Endpoint, error) {
	return []domain.Endpoint{stored}, s.err
}

func (s *stub) Create(_ context.Context, actor webhooksapp.Actor, values domain.Values) (domain.Endpoint, string, error) {
	s.actor, s.values = actor, values
	return stored, signingSecret, s.err
}

func (s *stub) Update(_ context.Context, actor webhooksapp.Actor, id string, values domain.Values, version int64) (domain.Endpoint, error) {
	s.actor, s.id, s.values, s.version = actor, id, values, version
	return stored, s.err
}

func (s *stub) RotateSecret(_ context.Context, actor webhooksapp.Actor, id string) (domain.Endpoint, string, error) {
	s.actor, s.id = actor, id
	return stored, signingSecret, s.err
}

func (s *stub) Delete(_ context.Context, actor webhooksapp.Actor, id string) error {
	s.actor, s.id = actor, id
	return s.err
}

type listStub struct{ *stub }

func (s listStub) Execute(_ context.Context, id string, limit int) ([]domain.Delivery, error) {
	s.id, s.limit = id, limit
	return []domain.Delivery{
		{ID: "d1", EventID: "e1", EventType: "content.published", State: domain.DeliveryPending, Attempts: 1,
			Payload: []byte("private"), NextAttemptAt: time.Unix(60, 0),
			Last: domain.Outcome{StatusCode: 500, Latency: 12 * time.Millisecond, ResponseBody: "oops", Failure: domain.FailureStatus, At: time.Unix(1, 0)}},
		{ID: "d2", EventID: "e2", EventType: "content.published", State: domain.DeliveryPending},
	}, s.err
}

type testStub struct{ *stub }

func (s testStub) Execute(_ context.Context, id string) (domain.Delivery, error) {
	s.id = id
	return domain.Delivery{ID: "d3", EventType: domain.TestEvent, State: domain.DeliveryPending}, s.err
}

func perform(t *testing.T, s *stub, signedIn bool, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	endpoints, err := NewEndpointHandler(s)
	require.NoError(t, err)
	deliveries, err := NewDeliveryHandler(listStub{s}, testStub{s})
	require.NoError(t, err)
	router := gin.New()
	router.Use(func(ctx *gin.Context) {
		if signedIn {
			requestContext := platformmiddleware.WithPendingPrincipal(ctx.Request.Context(), "user")
			requestContext, _ = platformmiddleware.PromotePendingPrincipal(requestContext)
			ctx.Request = ctx.Request.WithContext(requestContext)
		}
	})
	router.GET("/webhooks", endpoints.List)
	router.POST("/webhooks", endpoints.Create)
	router.PUT("/webhooks/:webhook_id", endpoints.Update)
	router.DELETE("/webhooks/:webhook_id", endpoints.Delete)
	router.POST("/webhooks/:webhook_id/secret", endpoints.RotateSecret)
	router.POST("/webhooks/:webhook_id/test", deliveries.Test)
	router.GET("/webhooks/:webhook_id/deliveries", deliveries.List)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(method, path, strings.NewReader(body)))
	return recorder
}

const createBody = `{"url":"https://hooks.example.com","description":"Shop","event_types":["content.published"],"enabled":true}`

func TestOnlyCreateAndRotateReturnTheSecret(t *testing.T) {
	list := perform(t, &stub{}, true, nethttp.MethodGet, "/webhooks", "")
	require.Equal(t, nethttp.StatusOK, list.Code)
	require.Equal(t, "no-store", list.Header().Get("Cache-Control"))
	for _, private := range []string{signingSecret, "secret", "nonce", "sealed"} {
		require.NotContains(t, list.Body.String(), private)
	}
	require.Contains(t, list.Body.String(), `"account.created"`)

	s := &stub{}
	created := perform(t, s, true, nethttp.MethodPost, "/webhooks", createBody)
	require.Equal(t, nethttp.StatusCreated, created.Code)
	require.Equal(t, "no-store", created.Header().Get("Cache-Control"))
	require.Contains(t, created.Body.String(), signingSecret)
	require.Equal(t, "user", s.actor.UserID)
	require.Equal(t, domain.Values{URL: "https://hooks.example.com", Description: "Shop", Events: []string{"content.published"}, Enabled: true}, s.values)

	rotated := perform(t, s, true, nethttp.MethodPost, "/webhooks/endpoint/secret", "")
	require.Equal(t, nethttp.StatusOK, rotated.Code)
	require.Equal(t, "no-store", rotated.Header().Get("Cache-Control"))
	require.Contains(t, rotated.Body.String(), signingSecret)
}

func TestUpdateNeedsEveryFieldAndAVersion(t *testing.T) {
	s := &stub{}
	body := strings.Replace(createBody, "{", `{"expected_version":3,`, 1)
	updated := perform(t, s, true, nethttp.MethodPut, "/webhooks/endpoint", body)
	require.Equal(t, nethttp.StatusOK, updated.Code)
	require.NotContains(t, updated.Body.String(), "secret")
	require.EqualValues(t, 3, s.version)
	require.Equal(t, "endpoint", s.id)
	for _, invalid := range []string{
		createBody, "{", `{"expected_version":3}`,
		strings.Replace(body, `"enabled":true`, `"enabled":true,"secret":"mine"`, 1),
		strings.Replace(body, `,"enabled":true`, "", 1),
	} {
		require.Equal(t, nethttp.StatusBadRequest, perform(t, &stub{}, true, nethttp.MethodPut, "/webhooks/endpoint", invalid).Code, invalid)
	}
}

func TestDeliveryLogHidesPayloads(t *testing.T) {
	s := &stub{}
	log := perform(t, s, true, nethttp.MethodGet, "/webhooks/endpoint/deliveries", "")
	require.Equal(t, nethttp.StatusOK, log.Code)
	require.Equal(t, webhooksapp.DefaultDeliveryLimit, s.limit)
	require.NotContains(t, log.Body.String(), "private")
	var body struct{ Items []map[string]any }
	require.NoError(t, json.Unmarshal(log.Body.Bytes(), &body))
	require.EqualValues(t, 500, body.Items[0]["status_code"])
	require.EqualValues(t, 12, body.Items[0]["latency_ms"])
	require.Equal(t, "http_status", body.Items[0]["failure"])
	require.Equal(t, "oops", body.Items[0]["response_body"])
	require.NotContains(t, body.Items[1], "last_attempt_at")
	require.NotContains(t, body.Items[1], "status_code")

	require.Equal(t, nethttp.StatusOK, perform(t, s, true, nethttp.MethodGet, "/webhooks/endpoint/deliveries?limit=7", "").Code)
	require.Equal(t, 7, s.limit)
	require.Equal(t, nethttp.StatusBadRequest, perform(t, s, true, nethttp.MethodGet, "/webhooks/endpoint/deliveries?limit=x", "").Code)
	require.Equal(t, nethttp.StatusAccepted, perform(t, s, true, nethttp.MethodPost, "/webhooks/endpoint/test", "").Code)
	require.Equal(t, nethttp.StatusNoContent, perform(t, s, true, nethttp.MethodDelete, "/webhooks/endpoint", "").Code)
}

func TestWritesNeedASignedInUser(t *testing.T) {
	require.Equal(t, nethttp.StatusUnauthorized, perform(t, &stub{}, false, nethttp.MethodPost, "/webhooks", createBody).Code)
	require.Equal(t, nethttp.StatusUnauthorized, perform(t, &stub{}, false, nethttp.MethodPost, "/webhooks/endpoint/secret", "").Code)
	require.Equal(t, nethttp.StatusUnauthorized, perform(t, &stub{}, false, nethttp.MethodDelete, "/webhooks/endpoint", "").Code)
}

func TestErrorsBecomeProblems(t *testing.T) {
	for err, want := range map[error]int{
		webhooksapp.ErrInvalidTarget: nethttp.StatusBadRequest, domain.ErrInvalidEndpoint: nethttp.StatusBadRequest,
		webhooksapp.ErrInvalidRequest: nethttp.StatusBadRequest, ports.ErrNotFound: nethttp.StatusNotFound,
		domain.ErrVersionConflict: nethttp.StatusConflict, webhooksapp.ErrTooManyEndpoints: nethttp.StatusConflict,
		webhooksapp.ErrEndpointDisabled: nethttp.StatusConflict,
		errors.New("dial tcp 10.0.0.8"): nethttp.StatusInternalServerError,
	} {
		result := perform(t, &stub{err: err}, true, nethttp.MethodPost, "/webhooks/endpoint/test", "")
		require.Equal(t, want, result.Code, err.Error())
		require.NotContains(t, result.Body.String(), "10.0.0.8")
	}
}
