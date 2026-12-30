package telemetry

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/korwlik23/go-api-starter/internal/platform/cache"
	"github.com/korwlik23/go-api-starter/internal/platform/ratelimit"
	"github.com/stretchr/testify/require"
)

func scrape(t *testing.T, metrics *Metrics) string {
	t.Helper()
	recorder := httptest.NewRecorder()
	metrics.Handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	require.Equal(t, http.StatusOK, recorder.Code)
	return recorder.Body.String()
}

func TestHTTPMetricsUseRouteTemplatesOnly(t *testing.T) {
	t.Parallel()

	metrics := NewMetrics()
	router := gin.New()
	router.Use(metrics.HTTP())
	router.GET("/users/:user_id", func(ctx *gin.Context) { ctx.Status(http.StatusNoContent) })
	router.GET("/broken", func(*gin.Context) { panic("boom") })
	send := func(method, path string) {
		router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(method, path, nil))
	}
	send(http.MethodGet, "/users/018f1f64?email=person@example.test")
	send(http.MethodGet, "/users/018f1f65")
	send(http.MethodGet, "/.env/secret-probe")
	send("MADEUP", "/users/018f1f66")
	require.Panics(t, func() { send(http.MethodGet, "/broken") }, "the panic is counted, not hidden")

	body := scrape(t, metrics)
	require.Contains(t, body, `http_requests_total{method="GET",route="/users/:user_id",status="204"} 2`)
	require.Contains(t, body, `http_requests_total{method="GET",route="unmatched",status="404"} 1`)
	require.Contains(t, body, `http_requests_total{method="other",route="unmatched",status="404"} 1`)
	require.Contains(t, body, `http_requests_total{method="GET",route="/broken",status="500"} 1`)
	require.Contains(t, body, `http_request_duration_seconds_count{method="GET",route="/users/:user_id"} 2`)
	for _, private := range []string{"018f1f6", "person@example.test", "secret-probe", "MADEUP"} {
		require.NotContains(t, body, private)
	}
}

type denyingDecider struct{ err error }

func (decider denyingDecider) Allow(policy, _ string) (ratelimit.Decision, error) {
	return ratelimit.Decision{Allowed: policy == "baseline"}, decider.err
}

func TestEventMetrics(t *testing.T) {
	t.Parallel()

	metrics := NewMetrics()
	body := scrape(t, metrics)
	require.Contains(t, body, `auth_failures_total{method="password"} 0`, "alerts need the series before the first failure")

	metrics.AuthFailure(AuthPassword)
	metrics.Record(cache.Metric{Name: "hit", Key: cache.Key{AccountID: "account-secret"}, Count: 3})
	limiter := metrics.RateLimits(denyingDecider{})
	for _, policy := range []string{"baseline", "login", "login"} {
		_, err := limiter.Allow(policy, "client-secret")
		require.NoError(t, err)
	}
	outage := errors.New("outage")
	_, err := metrics.RateLimits(denyingDecider{err: outage}).Allow("mfa", "client-secret")
	require.ErrorIs(t, err, outage)

	body = scrape(t, metrics)
	require.Contains(t, body, `auth_failures_total{method="password"} 1`)
	require.Contains(t, body, `cache_events_total{event="hit"} 3`)
	require.Contains(t, body, `rate_limit_denied_total{policy="login"} 2`)
	require.NotContains(t, body, `policy="baseline"`)
	require.NotContains(t, body, `policy="mfa"`)
	require.NotContains(t, body, "secret")
}

func TestJobMetricsSurviveADatabaseFailure(t *testing.T) {
	t.Parallel()

	metrics := NewMetrics()
	var failure error
	metrics.WatchJobs(func(ctx context.Context) (map[string]int64, error) {
		_, bounded := ctx.Deadline()
		require.True(t, bounded)
		return map[string]int64{"queued": 4, "failed": 1}, failure
	})
	body := scrape(t, metrics)
	require.Contains(t, body, `jobs{state="queued"} 4`)
	require.Contains(t, body, `jobs{state="failed"} 1`)

	failure = errors.New("database password=hunter2 unreachable")
	body = scrape(t, metrics)
	require.NotContains(t, body, `jobs{`)
	require.NotContains(t, body, "hunter2")
	require.Contains(t, body, "go_goroutines")
}
