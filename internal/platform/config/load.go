package config

import (
	"fmt"
)

type LookupFunc func(key string) (string, bool)

// Load reads configuration through lookup and converts every supported setting
// to its runtime type. Policy validation is intentionally kept separate.
func Load(lookup LookupFunc) (Config, error) {
	if lookup == nil {
		return Config{}, fmt.Errorf("config: lookup function is required")
	}

	var cfg Config
	var err error

	if cfg.App.Environment, err = environmentValue(lookup, "APP_ENV"); err != nil {
		return Config{}, err
	}
	if cfg.App.Name, err = stringValue(lookup, "APP_NAME"); err != nil {
		return Config{}, err
	}
	if cfg.HTTP.Address, err = stringValue(lookup, "HTTP_ADDRESS"); err != nil {
		return Config{}, err
	}
	if cfg.HTTP.ReadHeaderTimeout, err = durationValue(lookup, "HTTP_READ_HEADER_TIMEOUT"); err != nil {
		return Config{}, err
	}
	if cfg.HTTP.ShutdownTimeout, err = durationValue(lookup, "HTTP_SHUTDOWN_TIMEOUT"); err != nil {
		return Config{}, err
	}
	if cfg.Log.Level, err = stringValue(lookup, "LOG_LEVEL"); err != nil {
		return Config{}, err
	}
	if cfg.Log.Format, err = stringValue(lookup, "LOG_FORMAT"); err != nil {
		return Config{}, err
	}
	if cfg.Origins.Public, err = originValue(lookup, "PUBLIC_ORIGIN"); err != nil {
		return Config{}, err
	}
	if cfg.Origins.Admin, err = originValue(lookup, "ADMIN_ORIGIN"); err != nil {
		return Config{}, err
	}
	if cfg.Origins.API, err = originValue(lookup, "API_ORIGIN"); err != nil {
		return Config{}, err
	}
	if cfg.HTTP.CORSAllowedOrigins, err = originListValue(lookup, "CORS_ALLOWED_ORIGINS"); err != nil {
		return Config{}, err
	}
	if cfg.HTTP.TrustedProxyCIDRs, err = listValue(lookup, "TRUSTED_PROXY_CIDRS"); err != nil {
		return Config{}, err
	}
	if cfg.Session.Store, err = stringValue(lookup, "SESSION_STORE"); err != nil {
		return Config{}, err
	}
	if cfg.Session.CookieName, err = stringValue(lookup, "SESSION_COOKIE_NAME"); err != nil {
		return Config{}, err
	}
	if cfg.Session.CookieSecure, err = boolValue(lookup, "SESSION_COOKIE_SECURE"); err != nil {
		return Config{}, err
	}
	if cfg.Session.IdleTimeout, err = durationValue(lookup, "SESSION_IDLE_TIMEOUT"); err != nil {
		return Config{}, err
	}
	if cfg.Session.AbsoluteTimeout, err = durationValue(lookup, "SESSION_ABSOLUTE_TIMEOUT"); err != nil {
		return Config{}, err
	}
	if cfg.Session.TokenPepper, err = rawValue(lookup, "SESSION_TOKEN_PEPPER"); err != nil {
		return Config{}, err
	}
	if cfg.Session.CSRFTokenPepper, err = rawValue(lookup, "CSRF_TOKEN_PEPPER"); err != nil {
		return Config{}, err
	}
	if cfg.Session.TOTPActiveKeyVersion, err = int64Value(lookup, "TOTP_ENCRYPTION_ACTIVE_VERSION"); err != nil {
		return Config{}, err
	}
	if cfg.Session.TOTPEncryptionKeys, err = rawValue(lookup, "TOTP_ENCRYPTION_KEYS_B64"); err != nil {
		return Config{}, err
	}
	if cfg.Authentication.Attempts.Threshold, err = uint64Value(lookup, "AUTH_ATTEMPT_THRESHOLD"); err != nil {
		return Config{}, err
	}
	if cfg.Authentication.Attempts.Window, err = durationValue(lookup, "AUTH_ATTEMPT_WINDOW"); err != nil {
		return Config{}, err
	}
	if cfg.Authentication.Attempts.LockDuration, err = durationValue(lookup, "AUTH_ATTEMPT_LOCK_DURATION"); err != nil {
		return Config{}, err
	}
	if cfg.Authentication.Attempts.CleanupBatch, err = intValue(lookup, "AUTH_ATTEMPT_CLEANUP_BATCH"); err != nil {
		return Config{}, err
	}
	if cfg.Authentication.AttemptFingerprintKey, err = rawValue(lookup, "AUTH_ATTEMPT_FINGERPRINT_KEY"); err != nil {
		return Config{}, err
	}
	if cfg.Authentication.Recovery.TokenActiveKeyVersion, err = int64Value(lookup, "RECOVERY_TOKEN_HMAC_ACTIVE_VERSION"); err != nil {
		return Config{}, err
	}
	if cfg.Authentication.Recovery.TokenHMACKeys, err = rawValue(lookup, "RECOVERY_TOKEN_HMAC_KEYS_B64"); err != nil {
		return Config{}, err
	}
	if cfg.Authentication.Recovery.DeliveryActiveKeyVersion, err = int64Value(lookup, "RECOVERY_DELIVERY_ENCRYPTION_ACTIVE_VERSION"); err != nil {
		return Config{}, err
	}
	if cfg.Authentication.Recovery.DeliveryEncryptionKeys, err = rawValue(lookup, "RECOVERY_DELIVERY_ENCRYPTION_KEYS_B64"); err != nil {
		return Config{}, err
	}
	if cfg.Authentication.Recovery.CodeActiveKeyVersion, err = int64Value(lookup, "MFA_RECOVERY_CODE_HMAC_ACTIVE_VERSION"); err != nil {
		return Config{}, err
	}
	if cfg.Authentication.Recovery.CodeHMACKeys, err = rawValue(lookup, "MFA_RECOVERY_CODE_HMAC_KEYS_B64"); err != nil {
		return Config{}, err
	}
	if cfg.Database.Driver, err = stringValue(lookup, "DB_DRIVER"); err != nil {
		return Config{}, err
	}
	if cfg.Database.Flavor, err = optionalStringValue(lookup, "DB_FLAVOR"); err != nil {
		return Config{}, err
	}
	if cfg.Database.Host, err = stringValue(lookup, "DB_HOST"); err != nil {
		return Config{}, err
	}
	if cfg.Database.Port, err = intValue(lookup, "DB_PORT"); err != nil {
		return Config{}, err
	}
	if cfg.Database.Name, err = stringValue(lookup, "DB_NAME"); err != nil {
		return Config{}, err
	}
	if cfg.Database.User, err = stringValue(lookup, "DB_USER"); err != nil {
		return Config{}, err
	}
	if cfg.Database.Password, err = rawValue(lookup, "DB_PASSWORD"); err != nil {
		return Config{}, err
	}
	if cfg.Database.TLSMode, err = stringValue(lookup, "DB_TLS_MODE"); err != nil {
		return Config{}, err
	}
	if cfg.Database.TimeZone, err = stringValue(lookup, "DB_TIME_ZONE"); err != nil {
		return Config{}, err
	}
	if cfg.Database.ConnectTimeout, err = durationValue(lookup, "DB_CONNECT_TIMEOUT"); err != nil {
		return Config{}, err
	}
	if cfg.Database.MigrationLockTimeout, err = durationValue(lookup, "DB_MIGRATION_LOCK_TIMEOUT"); err != nil {
		return Config{}, err
	}
	if cfg.Database.MaxOpenConnections, err = intValue(lookup, "DB_MAX_OPEN_CONNECTIONS"); err != nil {
		return Config{}, err
	}
	if cfg.Database.MaxIdleConnections, err = intValue(lookup, "DB_MAX_IDLE_CONNECTIONS"); err != nil {
		return Config{}, err
	}
	if cfg.Database.ConnectionMaxLifetime, err = durationValue(lookup, "DB_CONNECTION_MAX_LIFETIME"); err != nil {
		return Config{}, err
	}
	if cfg.Modules.Enabled, err = optionalListValue(lookup, "MODULES_ENABLED"); err != nil {
		return Config{}, err
	}
	if cfg.Webhooks.ActiveKeyVersion, err = defaultInt64Value(lookup, "WEBHOOK_ENCRYPTION_ACTIVE_VERSION", 1); err != nil {
		return Config{}, err
	}
	if cfg.Webhooks.EncryptionKeys, err = optionalRawValue(lookup, "WEBHOOK_ENCRYPTION_KEYS_B64"); err != nil {
		return Config{}, err
	}
	if cfg.Analytics.RetentionDays, err = defaultIntValue(lookup, "ANALYTICS_RETENTION_DAYS", 400); err != nil {
		return Config{}, err
	}
	if cfg.OIDC.Providers, err = optionalListValue(lookup, "OIDC_PROVIDERS"); err != nil {
		return Config{}, err
	}
	if cfg.OIDC.Issuers, err = optionalStringValue(lookup, "OIDC_ISSUERS"); err != nil {
		return Config{}, err
	}
	if cfg.OIDC.ClientIDs, err = optionalStringValue(lookup, "OIDC_CLIENT_IDS"); err != nil {
		return Config{}, err
	}
	if cfg.OIDC.ClientSecrets, err = optionalRawValue(lookup, "OIDC_CLIENT_SECRETS"); err != nil {
		return Config{}, err
	}
	if cfg.OIDC.DisplayNames, err = optionalStringValue(lookup, "OIDC_DISPLAY_NAMES"); err != nil {
		return Config{}, err
	}
	if cfg.OIDC.LinkByEmail, err = defaultBoolValue(lookup, "OIDC_LINK_BY_EMAIL", true); err != nil {
		return Config{}, err
	}
	if cfg.JWT.ActiveKeyVersion, err = defaultInt64Value(lookup, "JWT_SIGNING_ACTIVE_VERSION", 1); err != nil {
		return Config{}, err
	}
	if cfg.JWT.SigningKeys, err = optionalRawValue(lookup, "JWT_SIGNING_KEYS_B64"); err != nil {
		return Config{}, err
	}
	if cfg.Localization.InitialLocales, err = listValue(lookup, "INITIAL_LOCALES"); err != nil {
		return Config{}, err
	}
	if cfg.Localization.DefaultLocale, err = stringValue(lookup, "DEFAULT_LOCALE"); err != nil {
		return Config{}, err
	}
	if cfg.Publishing.PublicAccountID, err = optionalStringValue(lookup, "PUBLIC_ACCOUNT_ID"); err != nil {
		return Config{}, err
	}
	if cfg.Docs.Admin, err = defaultBoolValue(lookup, "API_DOCS_ADMIN", false); err != nil {
		return Config{}, err
	}
	if cfg.Media.StorageRoot, err = optionalStringValue(lookup, "MEDIA_STORAGE_ROOT"); err != nil {
		return Config{}, err
	}
	if cfg.Media.StorageDriver, err = defaultStringValue(lookup, "MEDIA_STORAGE_DRIVER", "local"); err != nil {
		return Config{}, err
	}
	if cfg.Media.S3.Endpoint, err = optionalStringValue(lookup, "MEDIA_S3_ENDPOINT"); err != nil {
		return Config{}, err
	}
	if cfg.Media.S3.Region, err = optionalStringValue(lookup, "MEDIA_S3_REGION"); err != nil {
		return Config{}, err
	}
	if cfg.Media.S3.Bucket, err = optionalStringValue(lookup, "MEDIA_S3_BUCKET"); err != nil {
		return Config{}, err
	}
	if cfg.Media.S3.AccessKey, err = optionalStringValue(lookup, "MEDIA_S3_ACCESS_KEY"); err != nil {
		return Config{}, err
	}
	if cfg.Media.S3.SecretKey, err = optionalRawValue(lookup, "MEDIA_S3_SECRET_KEY"); err != nil {
		return Config{}, err
	}
	if cfg.Media.S3.UsePathStyle, err = defaultBoolValue(lookup, "MEDIA_S3_PATH_STYLE", true); err != nil {
		return Config{}, err
	}
	if cfg.Identity.RegistrationEnabled, err = defaultBoolValue(
		lookup, "IDENTITY_REGISTRATION_ENABLED", true,
	); err != nil {
		return Config{}, err
	}
	if cfg.Mail.Driver, err = defaultStringValue(lookup, "MAIL_DRIVER", "local"); err != nil {
		return Config{}, err
	}
	if cfg.Mail.LocalRoot, err = defaultStringValue(lookup, "MAIL_LOCAL_ROOT", "./var/mail"); err != nil {
		return Config{}, err
	}
	if cfg.Mail.SMTP.Host, err = optionalStringValue(lookup, "MAIL_SMTP_HOST"); err != nil {
		return Config{}, err
	}
	if cfg.Mail.SMTP.Port, err = defaultIntValue(lookup, "MAIL_SMTP_PORT", 587); err != nil {
		return Config{}, err
	}
	if cfg.Mail.SMTP.Username, err = optionalStringValue(lookup, "MAIL_SMTP_USERNAME"); err != nil {
		return Config{}, err
	}
	if cfg.Mail.SMTP.Password, err = optionalRawValue(lookup, "MAIL_SMTP_PASSWORD"); err != nil {
		return Config{}, err
	}
	if cfg.Mail.SMTP.From, err = optionalStringValue(lookup, "MAIL_FROM"); err != nil {
		return Config{}, err
	}
	if cfg.Mail.SMTP.TLSMode, err = defaultStringValue(lookup, "MAIL_TLS_MODE", "starttls"); err != nil {
		return Config{}, err
	}
	if cfg.RateLimits.Baseline, err = rateLimitValue(lookup, "RATE_LIMIT_BASELINE_CAPACITY", "RATE_LIMIT_BASELINE_WINDOW"); err != nil {
		return Config{}, err
	}
	if cfg.RateLimits.Login, err = rateLimitValue(lookup, "RATE_LIMIT_LOGIN_CAPACITY", "RATE_LIMIT_LOGIN_WINDOW"); err != nil {
		return Config{}, err
	}
	if cfg.RateLimits.Recovery, err = rateLimitValue(lookup, "RATE_LIMIT_RECOVERY_CAPACITY", "RATE_LIMIT_RECOVERY_WINDOW"); err != nil {
		return Config{}, err
	}
	if cfg.RateLimits.MFA, err = rateLimitValue(lookup, "RATE_LIMIT_MFA_CAPACITY", "RATE_LIMIT_MFA_WINDOW"); err != nil {
		return Config{}, err
	}
	if cfg.Redis.Enabled, err = boolValue(lookup, "REDIS_ENABLED"); err != nil {
		return Config{}, err
	}
	if cfg.Redis.Address, err = stringValue(lookup, "REDIS_ADDRESS"); err != nil {
		return Config{}, err
	}
	if cfg.Redis.Password, err = rawValue(lookup, "REDIS_PASSWORD"); err != nil {
		return Config{}, err
	}
	if cfg.Redis.Database, err = intValue(lookup, "REDIS_DATABASE"); err != nil {
		return Config{}, err
	}
	if cfg.RateLimits.Store, err = defaultStringValue(lookup, "RATE_LIMIT_STORE", "memory"); err != nil {
		return Config{}, err
	}
	if cfg.Metrics.Listen, err = defaultStringValue(lookup, "METRICS_LISTEN", ""); err != nil {
		return Config{}, err
	}
	if cfg.Cache.Store, err = defaultStringValue(lookup, "CACHE_STORE", "memory"); err != nil {
		return Config{}, err
	}

	return cfg, nil
}
