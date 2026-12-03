package config

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestModulesEnabledIsAnOptionalList(t *testing.T) {
	t.Parallel()

	read := func(value string, present bool) []string {
		values, err := optionalListValue(func(string) (string, bool) { return value, present }, "MODULES_ENABLED")
		require.NoError(t, err)
		return values
	}
	require.Empty(t, read("", false))
	require.Empty(t, read("  ", true))
	require.Equal(t, []string{"api_keys", "webhooks"}, read(" api_keys, ,webhooks ", true))
}
