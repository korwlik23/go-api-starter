package telemetry

import (
	"context"
	"database/sql"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/korwlik23/go-api-starter/internal/platform/cache"
	"github.com/korwlik23/go-api-starter/internal/platform/ratelimit"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

const jobCountTimeout = 2 * time.Second

// AuthMethod is the check a sign-in attempt failed.
type AuthMethod string

const (
	AuthPassword     AuthMethod = "password"
	AuthTOTP         AuthMethod = "totp"
	AuthRecoveryCode AuthMethod = "recovery_code"
	AuthOIDC         AuthMethod = "oidc"
)

// Metrics counts what the API does. Labels take values from a fixed set only:
// never ids, raw paths, addresses or anything else a client can choose.
type Metrics struct {
	registry     *prometheus.Registry
	requests     *prometheus.CounterVec
	duration     *prometheus.HistogramVec
	authFailures *prometheus.CounterVec
	rateDenied   *prometheus.CounterVec
	cacheEvents  *prometheus.CounterVec
}

func NewMetrics() *Metrics {
	metrics := &Metrics{
		registry: prometheus.NewRegistry(),
		requests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "http_requests_total", Help: "Finished HTTP requests.",
		}, []string{"method", "route", "status"}),
		duration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name: "http_request_duration_seconds", Help: "Time to answer HTTP requests.",
			Buckets: []float64{.005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10},
		}, []string{"method", "route"}),
		authFailures: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "auth_failures_total", Help: "Sign-in attempts with wrong credentials.",
		}, []string{"method"}),
		rateDenied: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "rate_limit_denied_total", Help: "Requests refused by a rate limit.",
		}, []string{"policy"}),
		cacheEvents: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "cache_events_total", Help: "Public content cache hits, misses and removals.",
		}, []string{"event"}),
	}
	metrics.registry.MustRegister(
		metrics.requests, metrics.duration, metrics.authFailures, metrics.rateDenied, metrics.cacheEvents,
		collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)
	for _, method := range []AuthMethod{AuthPassword, AuthTOTP, AuthRecoveryCode, AuthOIDC} {
		metrics.authFailures.WithLabelValues(string(method))
	}
	return metrics
}

// Handler serves every metric. One failing source does not hide the others.
func (metrics *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(metrics.registry, promhttp.HandlerOpts{ErrorHandling: promhttp.ContinueOnError})
}

// HTTP counts requests under their route template. A panic counts as a 500 and
// continues to the server.
func (metrics *Metrics) HTTP() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		started, finished := time.Now(), false
		defer func() {
			status := ctx.Writer.Status()
			if !finished {
				status = http.StatusInternalServerError
			}
			route := ctx.FullPath()
			if route == "" {
				route = "unmatched"
			}
			method := methodLabel(ctx.Request.Method)
			metrics.requests.WithLabelValues(method, route, strconv.Itoa(status)).Inc()
			metrics.duration.WithLabelValues(method, route).Observe(time.Since(started).Seconds())
		}()
		ctx.Next()
		finished = true
	}
}

func methodLabel(method string) string {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut,
		http.MethodPatch, http.MethodDelete, http.MethodOptions:
		return method
	default:
		return "other"
	}
}

func (metrics *Metrics) AuthFailure(method AuthMethod) {
	metrics.authFailures.WithLabelValues(string(method)).Inc()
}

// Record implements cache.MetricsHook. The cache key is left out on purpose.
func (metrics *Metrics) Record(event cache.Metric) {
	metrics.cacheEvents.WithLabelValues(event.Name).Add(float64(event.Count))
}

// RateLimits counts the refusals of a limiter.
func (metrics *Metrics) RateLimits(limiter ratelimit.Decider) ratelimit.Decider {
	return countingDecider{limiter: limiter, denied: metrics.rateDenied}
}

type countingDecider struct {
	limiter ratelimit.Decider
	denied  *prometheus.CounterVec
}

func (decider countingDecider) Allow(policyName, clientKey string) (ratelimit.Decision, error) {
	decision, err := decider.limiter.Allow(policyName, clientKey)
	if err == nil && !decision.Allowed {
		decider.denied.WithLabelValues(policyName).Inc()
	}
	return decision, err
}

// WatchDatabase reports the connection pool.
func (metrics *Metrics) WatchDatabase(db *sql.DB) {
	metrics.registry.MustRegister(collectors.NewDBStatsCollector(db, "primary"))
}

// WatchJobs reports background jobs by state, counted when metrics are read.
func (metrics *Metrics) WatchJobs(count func(context.Context) (map[string]int64, error)) {
	metrics.registry.MustRegister(jobCollector{
		count:       count,
		description: prometheus.NewDesc("jobs", "Unfinished background jobs.", []string{"state"}, nil),
	})
}

type jobCollector struct {
	count       func(context.Context) (map[string]int64, error)
	description *prometheus.Desc
}

func (collector jobCollector) Describe(descriptions chan<- *prometheus.Desc) {
	descriptions <- collector.description
}

func (collector jobCollector) Collect(values chan<- prometheus.Metric) {
	ctx, cancel := context.WithTimeout(context.Background(), jobCountTimeout)
	defer cancel()
	counts, err := collector.count(ctx)
	if err != nil {
		values <- prometheus.NewInvalidMetric(collector.description, err)
		return
	}
	for state, total := range counts {
		values <- prometheus.MustNewConstMetric(collector.description, prometheus.GaugeValue, float64(total), state)
	}
}

var _ cache.MetricsHook = (*Metrics)(nil)
