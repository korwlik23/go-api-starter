package config

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDisabledRedisIsNotValidated(t *testing.T) {
	t.Parallel()

	require.NoError(t, validateRedisConfig("production", RedisConfig{
		Address: "not an address", Password: "CHANGE_ME", Database: -1,
	}))
}

func TestEnabledRedisRequiresAUsableEndpoint(t *testing.T) {
	t.Parallel()

	valid := RedisConfig{Enabled: true, Address: "redis:6379", Password: "a-real-password"}
	require.NoError(t, validateRedisConfig("production", valid))

	ipv6 := valid
	ipv6.Address = "[::1]:6379"
	require.NoError(t, validateRedisConfig("production", ipv6))

	for _, address := range []string{
		"", "redis", ":6379", "redis:", "redis:0", "redis:65536", "redis:port",
		"redis://redis:6379", "user:secret@redis:6379", "redis host:6379",
	} {
		invalid := valid
		invalid.Address = address
		require.ErrorContains(t, validateRedisConfig("production", invalid), "REDIS_ADDRESS", address)
	}

	negative := valid
	negative.Database = -1
	require.ErrorContains(t, validateRedisConfig("production", negative), "REDIS_DATABASE")
}

func TestEnabledRedisNeedsAPasswordOutsideDevelopment(t *testing.T) {
	t.Parallel()

	for _, password := range []string{"", "   ", "CHANGE_ME", "development-only-redis-password"} {
		cfg := RedisConfig{Enabled: true, Address: "redis:6379", Password: password}
		require.ErrorContains(t, validateRedisConfig("production", cfg), "REDIS_PASSWORD")
	}
	for _, environment := range []Environment{"development", "test"} {
		cfg := RedisConfig{Enabled: true, Address: "127.0.0.1:6379"}
		require.NoError(t, validateRedisConfig(environment, cfg))
	}
}

func TestRedisValidationNeverEchoesThePassword(t *testing.T) {
	t.Parallel()

	err := validateRedisConfig("production", RedisConfig{
		Enabled: true, Address: "user:address-secret@redis:6379", Password: "password-secret",
	})
	require.Error(t, err)
	require.NotContains(t, err.Error(), "address-secret")
	require.NotContains(t, err.Error(), "password-secret")
}

func TestValidateChecksRedis(t *testing.T) {
	t.Parallel()

	cfg := validSecurityConfig()
	cfg.Redis = RedisConfig{Enabled: true, Address: "redis"}
	require.ErrorContains(t, Validate(cfg), "REDIS_ADDRESS")
}
