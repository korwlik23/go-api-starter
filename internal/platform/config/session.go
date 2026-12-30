package config

func validateSessionStore(store string, redis RedisConfig) error {
	switch store {
	case "", "database":
		return nil
	case "redis":
		if !redis.Enabled {
			return invalidKeyError("SESSION_STORE", "redis requires REDIS_ENABLED=true")
		}
		return nil
	default:
		return invalidKeyError("SESSION_STORE", "must be database or redis")
	}
}
