package config

import (
	"bytes"
	"encoding/base64"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestA3(t *testing.T) {
	t.Parallel()

	requiredTests := []struct {
		name  string
		key   string
		clear func(*Config)
	}{
		{
			name: "session token pepper",
			key:  "SESSION_TOKEN_PEPPER",
			clear: func(cfg *Config) {
				cfg.Session.TokenPepper = ""
			},
		},
		{
			name: "CSRF token pepper",
			key:  "CSRF_TOKEN_PEPPER",
			clear: func(cfg *Config) {
				cfg.Session.CSRFTokenPepper = ""
			},
		},
		{
			name: "TOTP encryption key",
			key:  "TOTP_ENCRYPTION_KEYS_B64",
			clear: func(cfg *Config) {
				cfg.Session.TOTPEncryptionKeys = ""
			},
		},
		{
			name: "auth attempt fingerprint key",
			key:  "AUTH_ATTEMPT_FINGERPRINT_KEY",
			clear: func(cfg *Config) {
				cfg.Authentication.AttemptFingerprintKey = ""
			},
		},
		{
			name: "database password",
			key:  "DB_PASSWORD",
			clear: func(cfg *Config) {
				cfg.Database.Password = ""
			},
		},
	}

	for _, test := range requiredTests {
		test := test
		t.Run("required/"+test.name, func(t *testing.T) {
			t.Parallel()

			cfg := validSecurityConfig()
			test.clear(&cfg)

			err := Validate(cfg)
			require.EqualError(t, err, "config: "+test.key+" is required")
		})
	}

	placeholderTests := []struct {
		name string
		key  string
		set  func(*Config, string)
	}{
		{
			name: "session token pepper",
			key:  "SESSION_TOKEN_PEPPER",
			set: func(cfg *Config, value string) {
				cfg.Session.TokenPepper = value
			},
		},
		{
			name: "CSRF token pepper",
			key:  "CSRF_TOKEN_PEPPER",
			set: func(cfg *Config, value string) {
				cfg.Session.CSRFTokenPepper = value
			},
		},
		{
			name: "TOTP encryption key",
			key:  "TOTP_ENCRYPTION_KEYS_B64",
			set: func(cfg *Config, value string) {
				cfg.Session.TOTPEncryptionKeys = value
			},
		},
		{
			name: "auth attempt fingerprint key",
			key:  "AUTH_ATTEMPT_FINGERPRINT_KEY",
			set: func(cfg *Config, value string) {
				cfg.Authentication.AttemptFingerprintKey = value
			},
		},
		{
			name: "database password",
			key:  "DB_PASSWORD",
			set: func(cfg *Config, value string) {
				cfg.Database.Password = value
			},
		},
	}

	for _, test := range placeholderTests {
		test := test
		t.Run("placeholder/"+test.name, func(t *testing.T) {
			t.Parallel()

			const secretValue = "CHANGE_ME"
			cfg := validSecurityConfig()
			test.set(&cfg, secretValue)

			err := Validate(cfg)
			require.EqualError(t, err, "config: "+test.key+" must not be a placeholder")
			require.NotContains(t, err.Error(), secretValue)
		})
	}

	bundledExampleTests := []struct {
		name  string
		key   string
		value string
		set   func(*Config, string)
	}{
		{
			name:  "session token pepper",
			key:   "SESSION_TOKEN_PEPPER",
			value: "development-only-session-token-pepper-not-for-production",
			set: func(cfg *Config, value string) {
				cfg.Session.TokenPepper = value
			},
		},
		{
			name:  "CSRF token pepper",
			key:   "CSRF_TOKEN_PEPPER",
			value: "development-only-csrf-token-pepper-not-for-production",
			set: func(cfg *Config, value string) {
				cfg.Session.CSRFTokenPepper = value
			},
		},
		{
			name:  "TOTP encryption key",
			key:   "TOTP_ENCRYPTION_KEYS_B64",
			value: "1:" + bundledTOTPFixture(),
			set: func(cfg *Config, value string) {
				cfg.Session.TOTPEncryptionKeys = value
			},
		},
		{
			name:  "auth attempt fingerprint key",
			key:   "AUTH_ATTEMPT_FINGERPRINT_KEY",
			value: "development-only-auth-attempt-fingerprint-key-not-for-production",
			set: func(cfg *Config, value string) {
				cfg.Authentication.AttemptFingerprintKey = value
			},
		},
		{
			name:  "database password",
			key:   "DB_PASSWORD",
			value: "development-only-database-password",
			set: func(cfg *Config, value string) {
				cfg.Database.Password = value
			},
		},
	}

	for _, test := range bundledExampleTests {
		test := test
		t.Run("production example/"+test.name, func(t *testing.T) {
			t.Parallel()

			cfg := validSecurityConfig()
			cfg.App.Environment = Environment("production")
			test.set(&cfg, test.value)

			err := Validate(cfg)
			require.EqualError(
				t,
				err,
				"config: "+test.key+" must not use a bundled example value outside development or test",
			)
			require.NotContains(t, err.Error(), test.value)
		})
	}

	t.Run("development permits bundled examples", func(t *testing.T) {
		t.Parallel()

		cfg := validSecurityConfig()
		cfg.App.Environment = Environment("development")
		for _, test := range bundledExampleTests {
			test.set(&cfg, test.value)
		}

		require.NoError(t, Validate(cfg))
	})
}

func TestValidateMailConfigDefaultsLocalAndRequiresSecureSMTP(t *testing.T) {
	t.Parallel()

	t.Run("default local driver", func(t *testing.T) {
		t.Parallel()
		cfg := validSecurityConfig()
		require.NoError(t, Validate(cfg))
	})
	t.Run("valid authenticated STARTTLS", func(t *testing.T) {
		t.Parallel()
		cfg := validSecurityConfig()
		cfg.Mail = MailConfig{
			Driver: "smtp",
			SMTP: SMTPMailConfig{
				Host: "smtp.example.test", Port: 587, Username: "mailer",
				Password: "smtp-password", From: "no-reply@example.test", TLSMode: "starttls",
			},
		}
		require.NoError(t, Validate(cfg))
	})
	t.Run("loopback permits no TLS in local development", func(t *testing.T) {
		t.Parallel()
		cfg := validSecurityConfig()
		cfg.Mail = MailConfig{
			Driver: "smtp",
			SMTP: SMTPMailConfig{
				Host: "127.0.0.1", Port: 1025, From: "no-reply@example.test", TLSMode: "none",
			},
		}
		require.NoError(t, Validate(cfg))
	})
	t.Run("remote SMTP refuses no TLS without echoing secrets", func(t *testing.T) {
		t.Parallel()
		cfg := validSecurityConfig()
		cfg.Mail = MailConfig{
			Driver: "smtp",
			SMTP: SMTPMailConfig{
				Host: "smtp.example.test", Port: 25, Username: "mailer",
				Password: "secret-smtp-password", From: "no-reply@example.test", TLSMode: "none",
			},
		}
		err := Validate(cfg)
		require.Error(t, err)
		require.NotContains(t, err.Error(), "secret-smtp-password")
	})
	t.Run("rejects incomplete SMTP credentials", func(t *testing.T) {
		t.Parallel()
		cfg := validSecurityConfig()
		cfg.Mail = MailConfig{
			Driver: "smtp",
			SMTP: SMTPMailConfig{
				Host: "smtp.example.test", Port: 587, Username: "mailer",
				From: "no-reply@example.test", TLSMode: "starttls",
			},
		}
		require.Error(t, Validate(cfg))
	})
	t.Run("rejects invalid driver and TLS mode", func(t *testing.T) {
		t.Parallel()
		cfg := validSecurityConfig()
		cfg.Mail.Driver = "other"
		require.Error(t, Validate(cfg))
		cfg.Mail.Driver = "smtp"
		cfg.Mail.SMTP = SMTPMailConfig{
			Host: "smtp.example.test", Port: 587, From: "no-reply@example.test", TLSMode: "disabled",
		}
		require.Error(t, Validate(cfg))
	})
}

func TestValidateMediaStorageConfig(t *testing.T) {
	t.Parallel()

	t.Run("local media remains optional", func(t *testing.T) {
		t.Parallel()
		cfg := validSecurityConfig()
		require.NoError(t, Validate(cfg))
	})
	t.Run("valid loopback MinIO endpoint", func(t *testing.T) {
		t.Parallel()
		cfg := validSecurityConfig()
		cfg.Media = MediaConfig{
			StorageDriver: "s3",
			S3: S3StorageConfig{
				Endpoint: "http://127.0.0.1:9000", Region: "us-east-1",
				Bucket: "private-bucket", AccessKey: "minio-access",
				SecretKey: "minio-secret", UsePathStyle: true,
			},
		}
		require.NoError(t, Validate(cfg))
	})
	t.Run("remote endpoint requires HTTPS", func(t *testing.T) {
		t.Parallel()
		cfg := validSecurityConfig()
		cfg.Media = validS3MediaConfig()
		cfg.Media.S3.Endpoint = "http://storage.example.test"
		require.Error(t, Validate(cfg))
	})
	t.Run("incomplete credentials and invalid bucket are rejected", func(t *testing.T) {
		t.Parallel()
		cfg := validSecurityConfig()
		cfg.Media = validS3MediaConfig()
		cfg.Media.S3.SecretKey = ""
		require.Error(t, Validate(cfg))
		cfg.Media = validS3MediaConfig()
		cfg.Media.S3.Bucket = "../public"
		require.Error(t, Validate(cfg))
	})
	t.Run("unknown storage driver is rejected", func(t *testing.T) {
		t.Parallel()
		cfg := validSecurityConfig()
		cfg.Media.StorageDriver = "remote"
		require.Error(t, Validate(cfg))
	})
}

func validS3MediaConfig() MediaConfig {
	return MediaConfig{
		StorageDriver: "s3",
		S3: S3StorageConfig{
			Endpoint: "https://s3.example.test", Region: "us-east-1",
			Bucket: "private-bucket", AccessKey: "access", SecretKey: "secret",
		},
	}
}

func validSecurityConfig() Config {
	return Config{
		Analytics: AnalyticsConfig{RetentionDays: 400},
		Session: SessionConfig{
			TokenPepper:          "session-token-pepper",
			CSRFTokenPepper:      "csrf-token-pepper",
			TOTPActiveKeyVersion: 1,
			TOTPEncryptionKeys:   "1:" + validTOTPFixture(),
		},
		Authentication: AuthenticationConfig{
			Attempts: AuthAttemptConfig{
				Threshold:    5,
				Window:       15 * time.Minute,
				LockDuration: 30 * time.Minute,
				CleanupBatch: 500,
			},
			AttemptFingerprintKey: "auth-attempt-fingerprint-key",
			Recovery: RecoveryConfig{
				TokenActiveKeyVersion:    1,
				TokenHMACKeys:            "1:" + recoveryKeyFixture(0x52),
				DeliveryActiveKeyVersion: 1,
				DeliveryEncryptionKeys:   "1:" + recoveryKeyFixture(0x53),
				CodeActiveKeyVersion:     1,
				CodeHMACKeys:             "1:" + recoveryKeyFixture(0x54),
			},
		},
		Database: DatabaseConfig{
			Driver:                "postgres",
			Host:                  "database.internal",
			Port:                  5432,
			Name:                  "go_lang_starter_test",
			User:                  "go_lang_starter_test",
			Password:              "database-password",
			TLSMode:               "disable",
			TimeZone:              "UTC",
			ConnectTimeout:        5 * time.Second,
			MigrationLockTimeout:  2 * time.Minute,
			MaxOpenConnections:    20,
			MaxIdleConnections:    5,
			ConnectionMaxLifetime: 30 * time.Minute,
		},
		RateLimits: RateLimitsConfig{
			Baseline: RateLimitConfig{Capacity: 120, Window: time.Minute},
			Login:    RateLimitConfig{Capacity: 5, Window: time.Minute},
			Recovery: RateLimitConfig{Capacity: 3, Window: 15 * time.Minute},
			MFA:      RateLimitConfig{Capacity: 5, Window: 5 * time.Minute},
		},
	}
}

func bundledTOTPFixture() string {
	return base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0x11}, 32))
}

func validTOTPFixture() string {
	return base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0x44}, 32))
}

func recoveryKeyFixture(value byte) string {
	return base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{value}, 32))
}
