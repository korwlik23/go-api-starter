package app

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// During a rolling deploy the new release migrates while the old one still
// answers. The old one must stay in rotation until it is replaced.
func TestARunningReleaseStaysReadyAfterANewerOneMigrates(t *testing.T) {
	client, _ := startCMS(t)
	ready := func() int {
		response, err := (&http.Client{Timeout: 10 * time.Second}).Get("http://" + client.address + "/readyz")
		require.NoError(t, err)
		require.NoError(t, response.Body.Close())
		return response.StatusCode
	}
	require.Equal(t, http.StatusOK, ready())
	require.NoError(t, Migrate(t.Context(), matrixLookup(t, bootstrapIntegrationLookup(t), []string{"search"})))
	require.Equal(t, http.StatusOK, ready())
}
