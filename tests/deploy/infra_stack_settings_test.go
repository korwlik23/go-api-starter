package deploy_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// The compose file names every variable it passes on, so a setting that is only
// in .env does nothing.
func TestEverySettingInTheExampleEnvironmentReachesTheCompose(t *testing.T) {
	compose, err := os.ReadFile(filepath.Join(templateDir, "docker-compose.yml"))
	require.NoError(t, err)
	known, err := os.ReadFile(filepath.Join("..", "..", ".env.example"))
	require.NoError(t, err)
	settings := projectEnv(t)
	for _, required := range []string{"MODULES_ENABLED", "WEBHOOK_ENCRYPTION_KEYS_B64", "ANALYTICS_RETENTION_DAYS", "OIDC_PROVIDERS", "OIDC_CLIENT_SECRETS", "JWT_SIGNING_KEYS_B64"} {
		require.Contains(t, settings, required)
	}
	text := string(compose)
	for key := range settings {
		if !strings.Contains(string(known), "\n"+key+"=") {
			continue // read by InfraStack, not by the API
		}
		require.True(t, strings.Contains(text, "${"+key+"}") || strings.Contains(text, "${"+key+":"), "%s never reaches a container", key)
	}
}
