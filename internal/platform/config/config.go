package config

import (
	"net/url"
	"time"
)

// Environment identifies the runtime profile selected for the application.
type Environment string

// Config contains the application configuration after environment values have
// been converted to their runtime types.
type Config struct {
	App            AppConfig
	HTTP           HTTPConfig
	Log            LogConfig
	Origins        OriginsConfig
	Session        SessionConfig
	Authentication AuthenticationConfig
	Database       DatabaseConfig
	Localization   LocalizationConfig
	Publishing     PublishingConfig
	Docs           DocsConfig
	Media          MediaConfig
	Mail           MailConfig
	Identity       IdentityConfig
	RateLimits     RateLimitsConfig
	Redis          RedisConfig
	Cache          CacheConfig
	Metrics        MetricsConfig
	Modules        ModulesConfig
	Webhooks       WebhooksConfig
	Analytics      AnalyticsConfig
	OIDC           OIDCConfig
	JWT            JWTConfig
}

// ModulesConfig lists the optional modules this deployment turns on. Core and
// default modules are always on; an empty list keeps every optional module off.
type ModulesConfig struct {
	Enabled []string
}

type AppConfig struct {
	Environment Environment
	Name        string
}

type HTTPConfig struct {
	Address            string
	ReadHeaderTimeout  time.Duration
	ShutdownTimeout    time.Duration
	TrustedProxyCIDRs  []string
	CORSAllowedOrigins []url.URL
}

type LogConfig struct {
	Level  string
	Format string
}

type OriginsConfig struct {
	Public url.URL
	Admin  url.URL
	API    url.URL
}

type SessionConfig struct {
	Store                string
	CookieName           string
	CookieSecure         bool
	IdleTimeout          time.Duration
	AbsoluteTimeout      time.Duration
	TokenPepper          string
	CSRFTokenPepper      string
	TOTPActiveKeyVersion int64
	TOTPEncryptionKeys   string
}

type AuthenticationConfig struct {
	Attempts              AuthAttemptConfig
	AttemptFingerprintKey string
	Recovery              RecoveryConfig
}

type RecoveryConfig struct {
	TokenActiveKeyVersion    int64
	TokenHMACKeys            string
	DeliveryActiveKeyVersion int64
	DeliveryEncryptionKeys   string
	CodeActiveKeyVersion     int64
	CodeHMACKeys             string
}

type DatabaseConfig struct {
	Driver                string
	Flavor                string
	Host                  string
	Port                  int
	Name                  string
	User                  string
	Password              string
	TLSMode               string
	TimeZone              string
	ConnectTimeout        time.Duration
	MigrationLockTimeout  time.Duration
	MaxOpenConnections    int
	MaxIdleConnections    int
	ConnectionMaxLifetime time.Duration
}

type LocalizationConfig struct {
	InitialLocales []string
	DefaultLocale  string
}

// PublishingConfig contains optional runtime selectors for the public CMS
// surface. An empty account ID keeps public publishing disabled until an
// operator explicitly selects the account exposed by this API process.
type PublishingConfig struct {
	PublicAccountID string
}

// DocsConfig controls the /docs API reference. The public OpenAPI document is
// always published there; the admin and site-server documents describe the
// whole back office and are listed only when an operator opts in.
type DocsConfig struct {
	Admin bool
}

// MediaConfig selects the private object-storage driver used by the media
// module. Remote providers do not change the media application contract.
type MediaConfig struct {
	StorageDriver string
	StorageRoot   string
	S3            S3StorageConfig
}

type S3StorageConfig struct {
	Endpoint     string
	Region       string
	Bucket       string
	AccessKey    string
	SecretKey    string
	UsePathStyle bool
}

type MailConfig struct {
	Driver    string
	LocalRoot string
	SMTP      SMTPMailConfig
}

type SMTPMailConfig struct {
	Host     string
	Port     int
	Username string
	Password string
	From     string
	TLSMode  string
}

type IdentityConfig struct {
	RegistrationEnabled bool
}

type RateLimitConfig struct {
	Capacity int
	Window   time.Duration
}

// RateLimitsConfig holds the policies and where requests are counted. Only
// Redis is shared between API instances.
type RateLimitsConfig struct {
	Store    string
	Baseline RateLimitConfig
	Login    RateLimitConfig
	Recovery RateLimitConfig
	MFA      RateLimitConfig
}

type RedisConfig struct {
	Enabled  bool
	Address  string
	Password string
	Database int
}

// MetricsConfig holds the address of the internal metrics listener. An empty
// address turns it off.
type MetricsConfig struct {
	Listen string
}

// CacheConfig selects where public read models are cached. Only Redis is
// shared between API instances.
type CacheConfig struct {
	Store string
}
