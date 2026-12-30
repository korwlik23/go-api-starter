package config

func validateCacheConfig(cfg CacheConfig, redis RedisConfig) error {
	switch cfg.Store {
	case "", "memory":
		return nil
	case "redis":
		if !redis.Enabled {
			return invalidKeyError("CACHE_STORE", "redis requires REDIS_ENABLED=true")
		}
		return nil
	default:
		return invalidKeyError("CACHE_STORE", "must be memory or redis")
	}
}
