package settings

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestManifestDeclaresPublicSiteSettingsRead(t *testing.T) {
	manifest := Manifest()
	found := false
	for _, route := range manifest.Routes {
		if route.Method == "GET" && route.Path == "/api/v1/public/site-settings" && route.Permission == "" {
			found = true
		}
	}
	require.True(t, found)
}
