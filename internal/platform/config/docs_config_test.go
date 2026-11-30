package config

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAPIDocsAdminIsAnOptionalBoolean(t *testing.T) {
	t.Parallel()

	read := func(value string, present bool) (bool, error) {
		return defaultBoolValue(func(string) (string, bool) { return value, present }, "API_DOCS_ADMIN", false)
	}
	for _, unset := range []struct {
		value   string
		present bool
	}{{"", false}, {"", true}, {"  ", true}} {
		enabled, err := read(unset.value, unset.present)
		require.NoError(t, err)
		require.False(t, enabled)
	}
	enabled, err := read("true", true)
	require.NoError(t, err)
	require.True(t, enabled)
	_, err = read("sometimes", true)
	require.ErrorContains(t, err, "API_DOCS_ADMIN")
}
