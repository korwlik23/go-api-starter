package config

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBundledExampleEnvironmentLoadsAndValidates(t *testing.T) {
	files, err := filepath.Glob("../../../.env*.example")
	require.NoError(t, err)
	require.NotEmpty(t, files)

	for _, path := range files {
		file, openErr := os.Open(path)
		require.NoError(t, openErr, path)
		values := make(map[string]string)
		scanner := bufio.NewScanner(file)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			key, value, ok := strings.Cut(line, "=")
			require.True(t, ok, "invalid example environment entry in %s", path)
			values[key] = value
		}
		require.NoError(t, scanner.Err(), path)
		require.NoError(t, file.Close(), path)

		for _, key := range []string{
			"MEDIA_STORAGE_DRIVER", "MEDIA_S3_ENDPOINT", "MEDIA_S3_REGION", "MEDIA_S3_BUCKET",
			"MEDIA_S3_ACCESS_KEY", "MEDIA_S3_SECRET_KEY", "MEDIA_S3_PATH_STYLE",
			"IDENTITY_REGISTRATION_ENABLED", "API_DOCS_ADMIN", "MODULES_ENABLED", "CACHE_STORE", "RATE_LIMIT_STORE", "METRICS_LISTEN",
			"WEBHOOK_ENCRYPTION_ACTIVE_VERSION", "WEBHOOK_ENCRYPTION_KEYS_B64", "ANALYTICS_RETENTION_DAYS",
			"OIDC_PROVIDERS", "OIDC_ISSUERS", "OIDC_CLIENT_IDS", "OIDC_CLIENT_SECRETS", "OIDC_DISPLAY_NAMES", "OIDC_LINK_BY_EMAIL",
			"JWT_SIGNING_ACTIVE_VERSION", "JWT_SIGNING_KEYS_B64",
			"MAIL_DRIVER", "MAIL_LOCAL_ROOT", "MAIL_SMTP_HOST", "MAIL_SMTP_PORT",
			"MAIL_SMTP_USERNAME", "MAIL_SMTP_PASSWORD", "MAIL_FROM", "MAIL_TLS_MODE",
		} {
			_, exists := values[key]
			require.True(t, exists, "%s is missing from %s", key, path)
		}

		cfg, loadErr := Load(func(key string) (string, bool) {
			value, ok := values[key]
			return value, ok
		})
		require.NoError(t, loadErr, path)
		require.NoError(t, Validate(cfg), path)
	}
}
