package config

import (
	"net"
	"strconv"
	"strings"
)

// validateRedisConfig ignores a disabled Redis, so deployments that do not use
// it never have to maintain its settings.
func validateRedisConfig(environment Environment, cfg RedisConfig) error {
	if !cfg.Enabled {
		return nil
	}
	if !validRedisAddress(cfg.Address) {
		return invalidKeyError("REDIS_ADDRESS", "must be host:port")
	}
	if cfg.Database < 0 {
		return invalidKeyError("REDIS_DATABASE", "must not be negative")
	}
	if allowsBundledExampleSecrets(environment) {
		return nil
	}
	password := strings.TrimSpace(cfg.Password)
	if password == "" || strings.EqualFold(password, "CHANGE_ME") ||
		isBundledExampleSecret("REDIS_PASSWORD", password) {
		return invalidKeyError(
			"REDIS_PASSWORD",
			"must be a real password outside development or test",
		)
	}
	return nil
}

func validRedisAddress(address string) bool {
	host, port, err := net.SplitHostPort(address)
	if err != nil || host == "" || strings.ContainsAny(host, "@/\\ \r\n\t\x00") {
		return false
	}
	number, err := strconv.Atoi(port)
	return err == nil && number >= 1 && number <= 65535
}
