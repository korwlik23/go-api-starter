package config

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestA2(t *testing.T) {
	t.Parallel()

	values := map[string]string{
		"APP_ENV":                                     "development",
		"APP_NAME":                                    "test-api",
		"HTTP_ADDRESS":                                "127.0.0.1:9090",
		"HTTP_READ_HEADER_TIMEOUT":                    "7s",
		"HTTP_SHUTDOWN_TIMEOUT":                       "21s",
		"LOG_LEVEL":                                   "debug",
		"LOG_FORMAT":                                  "json",
		"PUBLIC_ORIGIN":                               "http://localhost:4321",
		"ADMIN_ORIGIN":                                "http://localhost:5173",
		"API_ORIGIN":                                  "http://localhost:9090",
		"CORS_ALLOWED_ORIGINS":                        "http://localhost:5173",
		"TRUSTED_PROXY_CIDRS":                         "",
		"SESSION_STORE":                               "database",
		"SESSION_COOKIE_NAME":                         "test_session",
		"SESSION_COOKIE_SECURE":                       "false",
		"SESSION_IDLE_TIMEOUT":                        "30m",
		"SESSION_ABSOLUTE_TIMEOUT":                    "12h",
		"SESSION_TOKEN_PEPPER":                        "test-session-pepper",
		"CSRF_TOKEN_PEPPER":                           "test-csrf-pepper",
		"TOTP_ENCRYPTION_ACTIVE_VERSION":              "1",
		"TOTP_ENCRYPTION_KEYS_B64":                    "1:ERERERERERERERERERERERERERERERERERERERERERE=",
		"AUTH_ATTEMPT_THRESHOLD":                      "5",
		"AUTH_ATTEMPT_WINDOW":                         "15m",
		"AUTH_ATTEMPT_LOCK_DURATION":                  "30m",
		"AUTH_ATTEMPT_CLEANUP_BATCH":                  "500",
		"AUTH_ATTEMPT_FINGERPRINT_KEY":                "test-auth-attempt-fingerprint-key",
		"RECOVERY_TOKEN_HMAC_ACTIVE_VERSION":          "1",
		"RECOVERY_TOKEN_HMAC_KEYS_B64":                "1:IiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiIiI=",
		"RECOVERY_DELIVERY_ENCRYPTION_ACTIVE_VERSION": "1",
		"RECOVERY_DELIVERY_ENCRYPTION_KEYS_B64":       "1:MzMzMzMzMzMzMzMzMzMzMzMzMzMzMzMzMzMzMzMzMzM=",
		"MFA_RECOVERY_CODE_HMAC_ACTIVE_VERSION":       "1",
		"MFA_RECOVERY_CODE_HMAC_KEYS_B64":             "1:RERERERERERERERERERERERERERERERERERERERERERE=",
		"DB_DRIVER":                                   "postgres",
		"DB_FLAVOR":                                   "",
		"DB_HOST":                                     "127.0.0.1",
		"DB_PORT":                                     "5432",
		"DB_NAME":                                     "go_lang_starter_test_config",
		"DB_USER":                                     "test-user",
		"DB_PASSWORD":                                 "test-password",
		"DB_TLS_MODE":                                 "disable",
		"DB_TIME_ZONE":                                "UTC",
		"DB_CONNECT_TIMEOUT":                          "5s",
		"DB_MIGRATION_LOCK_TIMEOUT":                   "2m",
		"DB_MAX_OPEN_CONNECTIONS":                     "20",
		"DB_MAX_IDLE_CONNECTIONS":                     "5",
		"DB_CONNECTION_MAX_LIFETIME":                  "30m",
		"INITIAL_LOCALES":                             "th,en,ja",
		"DEFAULT_LOCALE":                              "th",
		"RATE_LIMIT_BASELINE_CAPACITY":                "120",
		"RATE_LIMIT_BASELINE_WINDOW":                  "1m",
		"RATE_LIMIT_LOGIN_CAPACITY":                   "5",
		"RATE_LIMIT_LOGIN_WINDOW":                     "1m",
		"RATE_LIMIT_RECOVERY_CAPACITY":                "3",
		"RATE_LIMIT_RECOVERY_WINDOW":                  "15m",
		"RATE_LIMIT_MFA_CAPACITY":                     "5",
		"RATE_LIMIT_MFA_WINDOW":                       "5m",
		"REDIS_ENABLED":                               "false",
		"REDIS_ADDRESS":                               "127.0.0.1:6379",
		"REDIS_PASSWORD":                              "",
		"REDIS_DATABASE":                              "0",
	}
	lookup := func(key string) (string, bool) {
		value, ok := values[key]
		return value, ok
	}

	cfg, err := Load(lookup)
	require.NoError(t, err)
	require.Equal(t, "test-api", cfg.App.Name)
	require.Equal(t, Environment("development"), cfg.App.Environment)
	require.Equal(t, "127.0.0.1:9090", cfg.HTTP.Address)
	require.Equal(t, 7*time.Second, cfg.HTTP.ReadHeaderTimeout)
	require.Equal(t, 21*time.Second, cfg.HTTP.ShutdownTimeout)
	require.Equal(t, "http://localhost:5173", cfg.Origins.Admin.String())
	require.Empty(t, cfg.HTTP.TrustedProxyCIDRs)
	require.False(t, cfg.Docs.Admin, "internal API documents stay off unless API_DOCS_ADMIN is set")
	require.False(t, cfg.Session.CookieSecure)
	require.Equal(t, 30*time.Minute, cfg.Session.IdleTimeout)
	require.Equal(t, uint64(5), cfg.Authentication.Attempts.Threshold)
	require.Equal(t, 30*time.Minute, cfg.Authentication.Attempts.LockDuration)
	require.Equal(t, 500, cfg.Authentication.Attempts.CleanupBatch)
	require.Equal(
		t,
		"test-auth-attempt-fingerprint-key",
		cfg.Authentication.AttemptFingerprintKey,
	)
	require.Equal(t, int64(1), cfg.Authentication.Recovery.TokenActiveKeyVersion)
	require.Equal(t, int64(1), cfg.Authentication.Recovery.DeliveryActiveKeyVersion)
	require.Equal(t, "postgres", cfg.Database.Driver)
	require.Empty(t, cfg.Database.Flavor)
	require.Equal(t, 5*time.Second, cfg.Database.ConnectTimeout)
	require.Equal(t, 2*time.Minute, cfg.Database.MigrationLockTimeout)
	require.Equal(t, []string{"th", "en", "ja"}, cfg.Localization.InitialLocales)
	require.Equal(t, "th", cfg.Localization.DefaultLocale)
	require.Empty(t, cfg.Publishing.PublicAccountID)
	require.Empty(t, cfg.Media.StorageRoot)
	require.Equal(t, "local", cfg.Media.StorageDriver)
	require.Equal(t, "local", cfg.Mail.Driver)
	require.Equal(t, "./var/mail", cfg.Mail.LocalRoot)
	require.True(t, cfg.Identity.RegistrationEnabled)
	require.Equal(t, 120, cfg.RateLimits.Baseline.Capacity)
	require.Equal(t, time.Minute, cfg.RateLimits.Baseline.Window)
	require.False(t, cfg.Redis.Enabled)
	require.Equal(t, "memory", cfg.Cache.Store)
	require.Empty(t, cfg.Metrics.Listen)
	require.Equal(t, "memory", cfg.RateLimits.Store)
	require.Equal(t, 0, cfg.Redis.Database)

	values["SESSION_TOKEN_PEPPER"] = ""
	values["CSRF_TOKEN_PEPPER"] = "  csrf-token-pepper  "
	values["TOTP_ENCRYPTION_KEYS_B64"] = "  1:ERERERERERERERERERERERERERERERERERERERERERE=  "
	values["DB_PASSWORD"] = "  database-password  "
	values["REDIS_PASSWORD"] = "  redis-password  "
	values["CACHE_STORE"] = " redis "
	values["METRICS_LISTEN"] = "127.0.0.1:9191"
	values["RATE_LIMIT_STORE"] = " redis "
	values["MAIL_DRIVER"] = "smtp"
	values["MAIL_SMTP_HOST"] = "smtp.example.test"
	values["MAIL_SMTP_PORT"] = "465"
	values["MAIL_SMTP_USERNAME"] = "mailer"
	values["MAIL_SMTP_PASSWORD"] = "  smtp-password  "
	values["MAIL_FROM"] = "Starter <no-reply@example.test>"
	values["MAIL_TLS_MODE"] = "implicit"
	values["IDENTITY_REGISTRATION_ENABLED"] = "false"
	values["MEDIA_STORAGE_DRIVER"] = "s3"
	values["MEDIA_S3_ENDPOINT"] = "http://127.0.0.1:9000"
	values["MEDIA_S3_REGION"] = "us-east-1"
	values["MEDIA_S3_BUCKET"] = "private-bucket"
	values["MEDIA_S3_ACCESS_KEY"] = "test-access-key"
	values["MEDIA_S3_SECRET_KEY"] = "  test-secret-key  "
	values["MEDIA_S3_PATH_STYLE"] = "false"

	cfg, err = Load(lookup)
	require.NoError(t, err)
	require.Empty(t, cfg.Session.TokenPepper)
	require.Equal(t, "  csrf-token-pepper  ", cfg.Session.CSRFTokenPepper)
	require.Equal(
		t,
		"  1:ERERERERERERERERERERERERERERERERERERERERERE=  ",
		cfg.Session.TOTPEncryptionKeys,
	)
	require.Equal(t, "  database-password  ", cfg.Database.Password)
	require.Equal(t, "  redis-password  ", cfg.Redis.Password)
	require.Equal(t, "redis", cfg.Cache.Store)
	require.Equal(t, "127.0.0.1:9191", cfg.Metrics.Listen)
	require.Equal(t, "redis", cfg.RateLimits.Store)
	require.Equal(t, "smtp", cfg.Mail.Driver)
	require.Equal(t, "smtp.example.test", cfg.Mail.SMTP.Host)
	require.Equal(t, 465, cfg.Mail.SMTP.Port)
	require.Equal(t, "mailer", cfg.Mail.SMTP.Username)
	require.Equal(t, "  smtp-password  ", cfg.Mail.SMTP.Password)
	require.Equal(t, "Starter <no-reply@example.test>", cfg.Mail.SMTP.From)
	require.Equal(t, "implicit", cfg.Mail.SMTP.TLSMode)
	require.False(t, cfg.Identity.RegistrationEnabled)
	require.Equal(t, "s3", cfg.Media.StorageDriver)
	require.Equal(t, "http://127.0.0.1:9000", cfg.Media.S3.Endpoint)
	require.Equal(t, "us-east-1", cfg.Media.S3.Region)
	require.Equal(t, "private-bucket", cfg.Media.S3.Bucket)
	require.Equal(t, "test-access-key", cfg.Media.S3.AccessKey)
	require.Equal(t, "  test-secret-key  ", cfg.Media.S3.SecretKey)
	require.False(t, cfg.Media.S3.UsePathStyle)
}
