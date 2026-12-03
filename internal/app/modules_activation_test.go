package app

import (
	"testing"

	"github.com/korwlik23/go-api-starter/internal/modular"
	"github.com/stretchr/testify/require"
)

func TestModuleActivationKeepsOptionalModulesOffByDefault(t *testing.T) {
	t.Parallel()

	enabled, err := enabledModuleConfiguration(activationRegistry(t), nil)
	require.NoError(t, err)
	require.Equal(t, map[string]bool{
		"core_base":     true,
		"default_cms":   true,
		"optional_keys": false,
		"optional_hook": false,
	}, enabled)
}

func TestModuleActivationEnablesListedOptionalModules(t *testing.T) {
	t.Parallel()

	enabled, err := enabledModuleConfiguration(
		activationRegistry(t),
		[]string{"optional_keys", "optional_keys"},
	)
	require.NoError(t, err)
	require.True(t, enabled["optional_keys"])
	require.False(t, enabled["optional_hook"])
	require.True(t, enabled["core_base"])
}

func TestModuleActivationRejectsInvalidRequests(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		requested []string
		message   string
	}{
		"unknown module": {
			requested: []string{"optional_typo"},
			message:   "MODULES_ENABLED: unknown module optional_typo",
		},
		"core module": {
			requested: []string{"core_base"},
			message:   "MODULES_ENABLED: module core_base is not optional",
		},
		"default module": {
			requested: []string{"default_cms"},
			message:   "MODULES_ENABLED: module default_cms is not optional",
		},
		"missing dependency": {
			requested: []string{"optional_hook"},
			message:   "MODULES_ENABLED: module optional_hook requires optional_keys",
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := enabledModuleConfiguration(activationRegistry(t), test.requested)
			require.EqualError(t, err, test.message)
		})
	}
}

func TestModuleActivationAcceptsShippedRegistryWithNothingRequested(t *testing.T) {
	t.Parallel()

	registry, err := Modules()
	require.NoError(t, err)
	enabled, err := enabledModuleConfiguration(registry, nil)
	require.NoError(t, err)
	_, err = modular.ProjectState(registry, enabled)
	require.NoError(t, err)
}

func activationRegistry(t *testing.T) *modular.Registry {
	t.Helper()

	manifest := func(id string, tier modular.Tier, dependencies ...string) modular.Manifest {
		return modular.Manifest{
			ID:           id,
			Tier:         tier,
			Disableable:  tier != modular.TierCore,
			Dependencies: dependencies,
			Migrations: []modular.Migration{
				{Dialect: "postgres"},
				{Dialect: "mariadb"},
				{Dialect: "mysql"},
			},
		}
	}
	registry, err := modular.NewRegistry([]modular.Manifest{
		manifest("core_base", modular.TierCore),
		manifest("default_cms", modular.TierDefault, "core_base"),
		manifest("optional_keys", modular.TierOptional, "core_base"),
		manifest("optional_hook", modular.TierOptional, "optional_keys"),
	})
	require.NoError(t, err)
	return registry
}
