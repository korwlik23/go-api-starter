package app

import (
	"net/http"
	"testing"

	"github.com/korwlik23/go-api-starter/internal/modular"
	"github.com/stretchr/testify/require"
)

// TestOptionalModulesHonourTheDisableContract runs against every optional module
// in the shipped registry, so a new module is covered the moment it is
// registered. Turned off, a module must expose no route, job or health check,
// and none of its permissions may be active. Turned on, its routes must reach
// their handlers.
func TestOptionalModulesHonourTheDisableContract(t *testing.T) {
	t.Parallel()

	registry, err := Modules()
	require.NoError(t, err)
	assertOptionalModulesHonourDisableContract(t, registry)
}

// The shipped registry may have no optional module yet; this keeps the
// contract itself exercised.
func TestDisableContractCheckerCoversASyntheticModule(t *testing.T) {
	t.Parallel()

	assertOptionalModulesHonourDisableContract(t, gateRegistry(t))
}

func assertOptionalModulesHonourDisableContract(t *testing.T, registry *modular.Registry) {
	t.Helper()

	baseline, err := enabledModuleConfiguration(registry, nil)
	require.NoError(t, err)

	for _, manifest := range registry.Ordered() {
		if manifest.Tier != modular.TierOptional {
			continue
		}
		t.Run(manifest.ID, func(t *testing.T) {
			require.True(t, manifest.Disableable, "optional module must be disableable")
			require.False(t, baseline[manifest.ID], "optional module must be off by default")

			disabled, err := modular.ProjectState(registry, baseline)
			require.NoError(t, err)
			state, exists := disabled.Module(manifest.ID)
			require.True(t, exists)
			require.Empty(t, state.Routes)
			require.Empty(t, state.Jobs)
			require.Empty(t, state.Health)
			for _, permission := range state.Permissions {
				require.False(t, permission.Active, permission.Key)
			}
			router := gatedRouter(t, registry, baseline)
			for _, route := range manifest.Routes {
				require.Equal(t, http.StatusNotFound, serve(router, route.Method, samplePath(route.Path)),
					"%s %s must be hidden while %s is off", route.Method, route.Path, manifest.ID)
			}

			enabled, err := enabledModuleConfiguration(registry, withOptionalDependencies(registry, manifest))
			require.NoError(t, err)
			router = gatedRouter(t, registry, enabled)
			for _, route := range manifest.Routes {
				require.Equal(t, http.StatusOK, serve(router, route.Method, samplePath(route.Path)),
					"%s %s must be served while %s is on", route.Method, route.Path, manifest.ID)
			}
		})
	}
}

// withOptionalDependencies lists the module and every optional module it needs.
func withOptionalDependencies(registry *modular.Registry, manifest modular.Manifest) []string {
	requested := []string{}
	var visit func(modular.Manifest)
	visit = func(current modular.Manifest) {
		if current.Tier == modular.TierOptional {
			requested = append(requested, current.ID)
		}
		for _, id := range current.Dependencies {
			if dependency, exists := registry.Manifest(id); exists {
				visit(dependency)
			}
		}
	}
	visit(manifest)
	return requested
}

// samplePath fills gin path parameters (":id", "*rest") with a value.
func samplePath(pattern string) string {
	out := []byte{}
	for index := 0; index < len(pattern); index++ {
		if pattern[index] == ':' || pattern[index] == '*' {
			out = append(out, 'x')
			for index < len(pattern) && pattern[index] != '/' {
				index++
			}
			index--
			continue
		}
		out = append(out, pattern[index])
	}
	return string(out)
}
