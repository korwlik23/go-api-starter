package config

// AnalyticsConfig says how many days of page view totals the optional analytics
// module keeps.
type AnalyticsConfig struct {
	RetentionDays int
}

func validateAnalyticsConfig(cfg AnalyticsConfig) error {
	if cfg.RetentionDays < 1 || cfg.RetentionDays > 3650 {
		return invalidKeyError("ANALYTICS_RETENTION_DAYS", "must be between 1 and 3650")
	}
	return nil
}
