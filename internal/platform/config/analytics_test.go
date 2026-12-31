package config

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAnalyticsRetentionIsBounded(t *testing.T) {
	require.NoError(t, validateAnalyticsConfig(AnalyticsConfig{RetentionDays: 400}))
	for _, days := range []int{0, -1, 3651} {
		require.ErrorContains(t, validateAnalyticsConfig(AnalyticsConfig{RetentionDays: days}), "ANALYTICS_RETENTION_DAYS")
	}
}
