package config

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMetricsListenAddress(t *testing.T) {
	t.Parallel()

	cfg := validSecurityConfig()
	cfg.HTTP.Address = "0.0.0.0:8080"
	for _, address := range []string{"", "127.0.0.1:9090", "0.0.0.0:9090", "[::1]:9090", ":9090"} {
		cfg.Metrics.Listen = address
		require.NoError(t, Validate(cfg), address)
	}
	for _, address := range []string{"9090", "127.0.0.1", "127.0.0.1:0", "127.0.0.1:http", "127.0.0.1:8080", "127.0.0.1:70000"} {
		cfg.Metrics.Listen = address
		require.ErrorContains(t, Validate(cfg), "METRICS_LISTEN", address)
	}
}
